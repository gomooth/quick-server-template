package main

import (
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"
)

// testArgs 一次 go test 命令行的拆分结果：flags 旗标、pkgs 包列表、
// rest 分隔符 "--" 及其后全部参数（透传给测试二进制，不再注入）
type testArgs struct {
	flags []string
	pkgs  []string
	rest  []string
}

// takeValueFlags 带独立值参数的 go test / go build 旗标表（来自 go help testflag、
// go help build）。等号形式（-count=1）自成一个 token 不落此表；可选值旗标
// （-shuffle、-cover、-buildvcs、-race 等）按无独立值处理，防止把包误吃成旗标值
var takeValueFlags = map[string]bool{
	"-bench": true, "-benchtime": true, "-blockprofile": true, "-count": true,
	"-covermode": true, "-coverpkg": true, "-coverprofile": true, "-cpuprofile": true,
	"-cpu": true, "-exec": true, "-fuzz": true, "-fuzzminimizetime": true,
	"-fuzztime": true, "-gcflags": true, "-gocoverdir": true, "-ldflags": true,
	"-list": true, "-memprofile": true, "-mutexprofile": true, "-o": true,
	"-outputdir": true, "-p": true, "-parallel": true, "-run": true,
	"-tags": true, "-testlogfile": true, "-timeout": true, "-trace": true,
	"-asmflags": true, "-mod": true, "-vet": true,
}

// splitTestArgs 把 go test 参数拆成旗标、包列表与 "--" 后透传三段：遇 "--" 其后
// 全部（含 "--"）进 rest 并停止；"- " 开头的 token 是旗标——命中独立值表的连同
// 下一个 token 进 flags，否则单个进 flags；其余进 pkgs。任一包参数以 .go 结尾
// （文件列表形态）返回 false，调用方不注入。
func splitTestArgs(args []string) (testArgs, bool) {
	var out testArgs
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			out.rest = append(out.rest, args[i:]...)
			break
		}
		if strings.HasPrefix(arg, "-") {
			if takeValueFlags[arg] && i+1 < len(args) {
				out.flags = append(out.flags, arg, args[i+1])
				i++
				continue
			}
			out.flags = append(out.flags, arg)
			continue
		}
		out.pkgs = append(out.pkgs, arg)
	}
	for _, pkg := range out.pkgs {
		if strings.HasSuffix(pkg, ".go") {
			return testArgs{}, false
		}
	}
	return out, true
}

// isVersionElement 判定 import path 末段是否版本元素：v 打头、次字符 1-9、其余全数字
func isVersionElement(elem string) bool {
	if len(elem) < 2 || elem[0] != 'v' || elem[1] < '1' || elem[1] > '9' {
		return false
	}
	for i := 2; i < len(elem); i++ {
		if elem[i] < '0' || elem[i] > '9' {
			return false
		}
	}
	return true
}

// execNameOf 镜像 go 命令的产物命名（DefaultExecName）：取 import path 末段，
// 末段为版本元素（v2、v10）时取上一段。模块模式恒成立（调用前已找到 go.mod），
// 不处理 GOPATH 单目录形态。
func execNameOf(importPath string) string {
	elem := path.Base(importPath)
	if elem != importPath && isVersionElement(elem) {
		return path.Base(path.Dir(importPath))
	}
	return elem
}

// pkgInfo go list 展开的一行结果：导入路径与包名
type pkgInfo struct {
	importPath string
	name       string
}

// listPackages 执行 go list -e -f '{{.ImportPath}}\t{{.Name}}' -- <pkgs> 展开包模式，
// cwd 即当前目录；命令非零退出返回 error。带 -e 时匹配失败的目录模式不致非零退出，
// 而是以模式原文回显 ImportPath（真实包的导入路径不会是相对路径形态），据此判失败。
func listPackages(pkgs []string) ([]pkgInfo, error) {
	argv := append([]string{"list", "-e", "-f", "{{.ImportPath}}\t{{.Name}}", "--"}, pkgs...)
	out, err := exec.Command("go", argv...).Output()
	if err != nil {
		return nil, err
	}
	data := strings.TrimRight(string(out), "\n")
	if data == "" {
		return nil, nil
	}
	infos := make([]pkgInfo, 0, strings.Count(data, "\n")+1)
	for _, line := range strings.Split(data, "\n") {
		ip, name, _ := strings.Cut(line, "\t")
		if isRelativeImportPath(ip) {
			return nil, fmt.Errorf("go list: 匹配失败的模式 %s", ip)
		}
		infos = append(infos, pkgInfo{importPath: ip, name: name})
	}
	return infos, nil
}

// isRelativeImportPath 判定是否相对路径形态（./ …、../ …、.、..）：真实导入路径
// 不会是相对路径，go list -e 对匹配失败的目录模式以模式原文回显 ImportPath
func isRelativeImportPath(ip string) bool {
	return ip == "." || ip == ".." ||
		strings.HasPrefix(ip, "./") || strings.HasPrefix(ip, "../")
}

// route 一路 go test 调用：包清单与分到的并发槽位数（0 = 未获槽，排队语义）
type route struct {
	pkgs  []string
	slots int
}

// planRoutes 把同名测试包拆进多路 go test：路数取产物键（execNameOf）的最大重名数，
// 同路键唯一，同名包才需要拆路。包按「键重名数降序、importPath 升序」排序后逐个
// 放进尚未持有该键的、当前包数最少的路，天然均衡（最大路 − 最小路 ≤ 1）。
// 槽位：路按包数降序，前 min(R, p) 路各 1 槽，余槽逐个加给最大的路（包数不减，
// 恒为第 0 路），其余路 slots=0；p<1 视为 1；无包返回 nil。
func planRoutes(pkgs []pkgInfo, p int) []route {
	if len(pkgs) == 0 {
		return nil
	}
	if p < 1 {
		p = 1
	}
	keys := make(map[string]string, len(pkgs)) // importPath → 产物键
	keyCount := make(map[string]int)
	for _, pkg := range pkgs {
		key := execNameOf(pkg.importPath)
		keys[pkg.importPath] = key
		keyCount[key]++
	}
	sorted := make([]pkgInfo, len(pkgs))
	copy(sorted, pkgs)
	sort.SliceStable(sorted, func(i, j int) bool {
		ci, cj := keyCount[keys[sorted[i].importPath]], keyCount[keys[sorted[j].importPath]]
		if ci != cj {
			return ci > cj
		}
		return sorted[i].importPath < sorted[j].importPath
	})
	routes := make([]route, 0, keyCount[keys[sorted[0].importPath]])
	for _, pkg := range sorted {
		key := keys[pkg.importPath]
		best := -1
		for i := range routes {
			if routeHasKey(routes[i], key, keys) {
				continue
			}
			// 并列时取最靠前的路，保证结果确定
			if best < 0 || len(routes[i].pkgs) < len(routes[best].pkgs) {
				best = i
			}
		}
		if best < 0 {
			routes = append(routes, route{pkgs: []string{pkg.importPath}})
			continue
		}
		routes[best].pkgs = append(routes[best].pkgs, pkg.importPath)
	}
	// 槽位：路按包数降序；前 min(R, p) 路各 1 槽，余槽逐个加给最大的路
	m := len(routes)
	if p < m {
		m = p
	}
	sort.SliceStable(routes, func(i, j int) bool { return len(routes[i].pkgs) > len(routes[j].pkgs) })
	for i := 0; i < m; i++ {
		routes[i].slots = 1
	}
	routes[0].slots += p - m
	return routes
}

// routeHasKey 判定一路是否已持有某产物键
func routeHasKey(r route, key string, keys map[string]string) bool {
	for _, ip := range r.pkgs {
		if keys[ip] == key {
			return true
		}
	}
	return false
}
