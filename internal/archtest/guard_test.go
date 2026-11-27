// Package archtest 架构守护测试（spec §11）：import 白名单红线，防模块化单体的边界风化。
// 规则集即 spec §8 的 import 白名单表——违规即红，CI 非 negotiable。
package archtest

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"server-api/testhelper"
)

var (
	moduleRe  = regexp.MustCompile(`^server-api/modules/([^/]+)`)
	faceRe    = regexp.MustCompile(`^server-api/modules/([^/]+)/(userapi|adminapi|openapi)/`)
	serviceRe = regexp.MustCompile(`^server-api/modules/([^/]+)/internal/service/`)
)

// loadDeps 一次 go list 取全模块直接 import 图：pkg → 直接依赖（仅本仓包，不含测试文件）。
// 规则作用于直接 import（白名单本意）：经 facade 根包的合法引用，其传递闭包
// 必然包含对方模块的内部包（Go 语义），不构成违规。
// 注意：go list 必须在仓库根执行（测试进程 cwd 是包目录，./... 会空转）。
func loadDeps(t *testing.T) map[string][]string {
	t.Helper()

	root, err := testhelper.FindProjectRoot()
	if err != nil {
		t.Fatalf("find project root failed: %v", err)
	}

	cmd := exec.Command("go", "list", "-f",
		`{{.ImportPath}}{{"\t"}}{{join .Imports " "}}`, "./...")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list failed: %v", err)
	}

	deps := make(map[string][]string)
	for _, line := range strings.Split(string(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		pkg := parts[0]
		var ds []string
		if len(parts) == 2 {
			for _, d := range strings.Fields(parts[1]) {
				if strings.HasPrefix(d, "server-api/") {
					ds = append(ds, d)
				}
			}
		}
		deps[pkg] = ds
	}
	return deps
}

// faceOf 判断包是否为面（userapi/adminapi/openapi）并返回其模块名。
func faceOf(pkg string) (string, bool) {
	m := faceRe.FindStringSubmatch(pkg)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// R1（spec §9.9）：平台层 internal/* 禁止 import 任何模块（零例外）。
func TestPlatformNoModuleImport(t *testing.T) {
	for pkg, ds := range loadDeps(t) {
		if !strings.HasPrefix(pkg, "server-api/internal/") {
			continue
		}
		for _, d := range ds {
			if strings.HasPrefix(d, "server-api/modules") {
				t.Errorf("平台包 %s 依赖了模块 %s（internal/* 零模块 import）", pkg, d)
			}
		}
	}
}

// R2（spec §8）：模块间只准 import 对方 facade 根包（server-api/modules/<name> 精确路径），
// 任何子包（internal/面）跨模块 import 即违规。cmd/（装配层）与 modules 根清单豁免。
func TestCrossModuleOnlyFacade(t *testing.T) {
	for pkg, ds := range loadDeps(t) {
		if strings.HasPrefix(pkg, "server-api/cmd/") || pkg == "server-api/modules" {
			continue
		}
		selfModule := ""
		if m := moduleRe.FindStringSubmatch(pkg); m != nil {
			selfModule = m[1]
		}
		for _, d := range ds {
			m := moduleRe.FindStringSubmatch(d)
			if m == nil || m[1] == selfModule {
				continue
			}
			// 跨模块：仅 facade 根包合法
			if d == "server-api/modules/"+m[1] {
				continue
			}
			t.Errorf("%s 跨模块 import 了 %s（模块间只准 import 对方 facade 根包）", pkg, d)
		}
	}
}

// R3（spec §8）：能力包互不依赖（同模块内 internal/service/* 各面隔离）。
func TestServicePackagesIsolated(t *testing.T) {
	for pkg, ds := range loadDeps(t) {
		if serviceRe.FindStringSubmatch(pkg) == nil {
			continue
		}
		for _, d := range ds {
			if d != pkg && serviceRe.FindStringSubmatch(d) != nil {
				t.Errorf("能力包 %s 依赖了兄弟能力包 %s（internal/service/* 互不依赖）", pkg, d)
			}
		}
	}
}

// R4（spec §8）：面间互不 import（任何模块的面，包括同模块）。
func TestFacesDoNotImportFaces(t *testing.T) {
	for pkg, ds := range loadDeps(t) {
		if _, ok := faceOf(pkg); !ok {
			continue
		}
		for _, d := range ds {
			if _, ok := faceOf(d); ok && d != pkg {
				t.Errorf("面 %s import 了其他面 %s（面间互不 import）", pkg, d)
			}
		}
	}
}

// R5（spec §8）：业务包（modules/*/internal/**）不依赖任何面。
func TestBusinessNoFaceImport(t *testing.T) {
	for pkg, ds := range loadDeps(t) {
		if !strings.HasPrefix(pkg, "server-api/modules/") ||
			!strings.Contains(pkg, "/internal/") {
			continue
		}
		for _, d := range ds {
			if _, ok := faceOf(d); ok {
				t.Errorf("业务包 %s 依赖了面 %s（core/service/dao/model 不得依赖面）", pkg, d)
			}
		}
	}
}
