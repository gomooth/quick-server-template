package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// captureStdio 在 fn 执行期间把进程级 stdout/stderr 换成管道并回收其内容：
// runRoutes 的直通路由子进程继承 fd、捕获路由 testrun 自身写出，两者都被收入。
// 本包用例不开 t.Parallel，进程级换管道不影响其他用例。
func captureStdio(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	outR, outW, err := os.Pipe()
	require.NoError(t, err)
	errR, errW, err := os.Pipe()
	require.NoError(t, err)
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW
	type result struct {
		data string
		err  error
	}
	read := func(r *os.File) <-chan result {
		ch := make(chan result, 1)
		go func() {
			b, err := io.ReadAll(r)
			ch <- result{string(b), err}
		}()
		return ch
	}
	outCh, errCh := read(outR), read(errR)
	defer func() {
		// fn 内 require 失败走 Goexit 时也复位并关写端，读协程得以收 EOF 退出
		os.Stdout, os.Stderr = oldOut, oldErr
		_ = outW.Close()
		_ = errW.Close()
	}()
	fn()
	os.Stdout, os.Stderr = oldOut, oldErr
	require.NoError(t, outW.Close())
	require.NoError(t, errW.Close())
	o, e := <-outCh, <-errCh
	require.NoError(t, o.err)
	require.NoError(t, e.err)
	_ = outR.Close()
	_ = errR.Close()
	return o.data, e.data
}

// startLog 以路的首包名作脚本键构造 sh -c 命令，并记录各路的启动时刻与分到的槽数
type startLog struct {
	mu    sync.Mutex
	at    map[string]time.Time
	slots map[string]int
}

func (l *startLog) mk(scripts map[string]string) func(route) *exec.Cmd {
	return func(r route) *exec.Cmd {
		l.mu.Lock()
		if l.at == nil {
			l.at = make(map[string]time.Time)
			l.slots = make(map[string]int)
		}
		l.at[r.pkgs[0]] = time.Now()
		l.slots[r.pkgs[0]] = r.slots
		l.mu.Unlock()
		return exec.Command("sh", "-c", scripts[r.pkgs[0]])
	}
}

func (l *startLog) started(label string) (time.Time, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.at[label], l.slots[label]
}

// shRoutes 按标签依序造 slots 槽的路，脚本以标签为键
func shRoutes(slots int, labels ...string) []route {
	out := make([]route, len(labels))
	for i, label := range labels {
		out[i] = route{pkgs: []string{label}, slots: slots}
	}
	return out
}

func TestBuildRouteArgv(t *testing.T) {
	args, ok := splitTestArgs([]string{"-short", "./...", "-count=1", "--", "-test.v"})
	require.True(t, ok)
	got := buildRouteArgv(route{pkgs: []string{"server-api/a", "server-api/b"}, slots: 2}, "-s -w", "/r/.dist/testbin", args)
	assert.Equal(t, []string{"go", "test", "-p", "2", "-ldflags", "-s -w", "-o", "/r/.dist/testbin/",
		"server-api/a", "server-api/b", "-short", "-count=1", "--", "-test.v"}, got)

	got = buildRouteArgv(route{pkgs: []string{"server-api/a"}, slots: 1}, "", "/r/.dist/testbin", args)
	assert.NotContains(t, got, "-ldflags", "ldflags 为空省略整对")
	assert.Equal(t, []string{"go", "test", "-p", "1", "-o", "/r/.dist/testbin/",
		"server-api/a", "-short", "-count=1", "--", "-test.v"}, got)
}

func TestIsGoTestRun(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		want bool
	}{
		{"go test 运行态", []string{"go", "test", "./..."}, true},
		{"带旗标仍是运行态", []string{"go", "test", "-short", "-count=1", "./...", "--", "-test.v"}, true},
		{"go 的绝对路径按 basename 判", []string{"/usr/local/go/bin/go", "test", "./..."}, true},
		{"-c 只编译不运行", []string{"go", "test", "-c", "./..."}, false},
		{"显式 -o 产物路径用户已定", []string{"go", "test", "-o", "x.test", "./..."}, false},
		{"显式 -o= 等号形式", []string{"go", "test", "-o=x.test", "./..."}, false},
		{"-failfast 分区后跨路失效", []string{"go", "test", "-failfast", "./..."}, false},
		{"go build 不注入", []string{"go", "build", "./..."}, false},
		{"go vet 不注入", []string{"go", "vet", "./..."}, false},
		{"仅 go 无子命令", []string{"go"}, false},
		{"空 argv", nil, false},
		{"同名前缀命令不算 go", []string{"gotest", "test", "./..."}, false},
		{"非 go 命令", []string{"make", "test"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, isGoTestRun(c.argv))
		})
	}
}

func TestRunRoutesExitCodeOrder(t *testing.T) {
	// 三路依路序：r1 退 0、r2 退 3、r3 退 7。并发启动的路退出顺序不定，顺序相关断言一律用
	// 槽位排队把执行序列钉死，不靠计时
	scripts := map[string]string{"r1": "echo r1; exit 0", "r2": "echo r2; exit 3", "r3": "echo r3; exit 7"}

	t.Run("并发三路：退出码按路序首个非零，捕获输出齐全", func(t *testing.T) {
		var code int
		out, _ := captureStdio(t, func() {
			code = runRoutes(shRoutes(1, "r1", "r2", "r3"), (&startLog{}).mk(scripts), -1)
		})
		assert.Equal(t, 3, code, "按路序第一个非零退出码，而非最大值 7")
		assert.ElementsMatch(t, []string{"r1", "r2", "r3"}, strings.Split(strings.TrimSpace(out), "\n"))
	})

	t.Run("串行执行：捕获路退出即整块写出，先退出先写", func(t *testing.T) {
		// 槽位只够一路：r1 → r2 → r3 依路序退出，r2 整块在 r3 之前
		routes := []route{{pkgs: []string{"r1"}, slots: 1}, {pkgs: []string{"r2"}, slots: 0}, {pkgs: []string{"r3"}, slots: 0}}
		var code int
		out, _ := captureStdio(t, func() { code = runRoutes(routes, (&startLog{}).mk(scripts), -1) })
		assert.Equal(t, 3, code)
		assert.Equal(t, "r1\nr2\nr3\n", out)
	})

	t.Run("退出顺序不等于路序：先退的 7 不抢后路的 3", func(t *testing.T) {
		// 只有 r3 有槽：r3 先跑先退（7），r1、r2 随后依序——按路序第一个非零仍是 r2 的 3
		routes := []route{{pkgs: []string{"r1"}, slots: 0}, {pkgs: []string{"r2"}, slots: 0}, {pkgs: []string{"r3"}, slots: 1}}
		var code int
		out, _ := captureStdio(t, func() { code = runRoutes(routes, (&startLog{}).mk(scripts), -1) })
		assert.Equal(t, 3, code, "退出顺序 r3(7)、r1(0)、r2(3)：按路序取 3，而非先退的 7")
		assert.Equal(t, "r3\nr1\nr2\n", out, "写出顺序跟退出顺序")
	})
}

func TestRunRoutesFlushStdoutThenStderr(t *testing.T) {
	// 捕获路退出时先写 stdout 再写 stderr、各自整块：stdout 与 stderr 指向同一条管道时顺序可见
	r, w, err := os.Pipe()
	require.NoError(t, err)
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	done := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	code := runRoutes(shRoutes(1, "a"), func(route) *exec.Cmd {
		return exec.Command("sh", "-c", "echo err0 >&2; echo out1; echo err1 >&2; echo out2")
	}, -1)
	os.Stdout, os.Stderr = oldOut, oldErr
	require.NoError(t, w.Close())

	assert.Equal(t, 0, code)
	assert.Equal(t, "out1\nout2\nerr0\nerr1\n", <-done, "stdout 整块在前、stderr 整块在后")
}

func TestRunRoutesLiveRoutePassthrough(t *testing.T) {
	// live 下标路直通 stdio（子进程继承 fd），其余接 bytes.Buffer 由 testrun 退出时写出
	cmds := make([]*exec.Cmd, 2)
	i := 0
	code := runRoutes(shRoutes(1, "a", "b"), func(r route) *exec.Cmd {
		cmds[i] = exec.Command("sh", "-c", "echo "+r.pkgs[0])
		i++
		return cmds[i-1]
	}, 0)
	assert.Equal(t, 0, code)
	require.Len(t, cmds, 2)
	assert.Same(t, os.Stdout, cmds[0].Stdout, "live 路直通 stdout")
	assert.Same(t, os.Stderr, cmds[0].Stderr, "live 路直通 stderr")
	_, ok := cmds[1].Stdout.(*bytes.Buffer)
	assert.True(t, ok, "非 live 路 stdout 接捕获缓冲")
	_, ok = cmds[1].Stderr.(*bytes.Buffer)
	assert.True(t, ok, "非 live 路 stderr 接捕获缓冲")
	assert.Same(t, os.Stdin, cmds[0].Stdin, "live 路 stdin 透传")
	assert.Same(t, os.Stdin, cmds[1].Stdin, "捕获路 stdin 同样透传")
}

func TestRunRoutesSlotsZeroQueued(t *testing.T) {
	// 启动顺序用标记文件钉死而不靠计时：排队路启动时在跑路必已退出（其退出前写的标记已在），
	// 否则排队路以 99 退出；余量槽的后续队首启动时前一位队首仍在跑（其标记 0.5s 后才写），
	// 否则以 98 退出——留给进程启动的余量远大于负载下的调度抖动
	t.Run("排队路在在跑路退出后才启动", func(t *testing.T) {
		dir := t.TempDir()
		marker := filepath.Join(dir, "a.done")
		scripts := map[string]string{"a": "touch " + marker, "b": "[ -f " + marker + " ] || exit 99; echo b"}
		log := &startLog{}
		var code int
		out, _ := captureStdio(t, func() {
			code = runRoutes([]route{{pkgs: []string{"a"}, slots: 1}, {pkgs: []string{"b"}, slots: 0}}, log.mk(scripts), -1)
		})
		assert.Equal(t, 0, code, "b 若先于 a 退出启动会以 99 退出")
		assert.Equal(t, "b\n", out)
		_, slotsB := log.started("b")
		assert.Equal(t, 1, slotsB, "队首拿到释放的槽（不超过自身包数），不致 -p 0")
	})

	t.Run("释放的槽按包数封顶，余量继续给下一位队首", func(t *testing.T) {
		dir := t.TempDir()
		aDone, bDone := filepath.Join(dir, "a.done"), filepath.Join(dir, "b.done")
		scripts := map[string]string{
			"a": "touch " + aDone,
			"b": "[ -f " + aDone + " ] || exit 99; sleep 0.5; touch " + bDone + "; echo b",
			"c": "[ -f " + aDone + " ] || exit 99; [ -f " + bDone + " ] && exit 98; echo c",
		}
		routes := []route{{pkgs: []string{"a"}, slots: 3}, {pkgs: []string{"b"}, slots: 0}, {pkgs: []string{"c"}, slots: 0}}
		log := &startLog{}
		var code int
		out, _ := captureStdio(t, func() { code = runRoutes(routes, log.mk(scripts), -1) })
		assert.Equal(t, 0, code, "98 = c 等 b 退出后才启动；99 = 未等 a 退出")
		assert.Equal(t, "c\nb\n", out, "b、c 同时在 a 退出后启动：c 立即回显，b 睡后回显")
		_, slotsB := log.started("b")
		_, slotsC := log.started("c")
		assert.Equal(t, 1, slotsB, "单包路最多取 1 槽")
		assert.Equal(t, 1, slotsC)
	})

	t.Run("全部排队退化为逐路串行", func(t *testing.T) {
		log := &startLog{}
		var code int
		out, _ := captureStdio(t, func() {
			code = runRoutes([]route{{pkgs: []string{"a"}, slots: 0}, {pkgs: []string{"b"}, slots: 0}},
				log.mk(map[string]string{"a": "echo a", "b": "echo b"}), -1)
		})
		assert.Equal(t, 0, code)
		assert.Equal(t, "a\nb\n", out)
		_, slotsA := log.started("a")
		_, slotsB := log.started("b")
		assert.Equal(t, 1, slotsA, "无槽可分时首路保底 1 槽")
		assert.Equal(t, 1, slotsB)
	})
}

func TestRunRoutesSignalExitCode(t *testing.T) {
	// 路命令自尽于 TERM：按 shell 惯例以 128+15 退出，与 runChild 口径一致
	code := runRoutes(shRoutes(1, "a"), (&startLog{}).mk(map[string]string{"a": "kill -TERM $$"}), -1)
	assert.Equal(t, 143, code)
}

func TestRunRoutesEdge(t *testing.T) {
	t.Run("无路直接成功", func(t *testing.T) {
		assert.Equal(t, 0, runRoutes(nil, func(route) *exec.Cmd {
			t.Fatal("无路不应构造命令")
			return nil
		}, 0))
	})

	t.Run("启动失败按 127", func(t *testing.T) {
		called := 0
		var code int
		_, stderr := captureStdio(t, func() {
			code = runRoutes(shRoutes(1, "a", "b"), func(route) *exec.Cmd {
				called++
				return exec.Command("no-such-command-xyz")
			}, -1)
		})
		assert.Equal(t, 127, code, "与 runChild 命令不存在的退出码一致")
		assert.Equal(t, 2, called)
		assert.Equal(t, 2, strings.Count(stderr, "启动命令失败"), "每路一条启动失败")
	})
}

func TestPlanTestRun(t *testing.T) {
	// go test 的用例进程 cwd 是包目录自身，相对模式用 "."；生产行为不变（coordinate 从仓根调用）
	plan, ok := planTestRun([]string{"go", "test", "-short", ".", "-count=1"}, 4, envOf(nil))
	require.True(t, ok)
	require.Len(t, plan.routes, 1)
	assert.True(t, strings.HasSuffix(plan.routes[0].pkgs[0], "testhelper/testrun"), plan.routes[0].pkgs[0])
	assert.Equal(t, 4, plan.routes[0].slots)
	assert.Equal(t, "-s -w", plan.ldflags)
	assert.Equal(t, []string{"-short", "-count=1"}, plan.args.flags)

	// 文件列表形态不注入
	_, ok = planTestRun([]string{"go", "test", "x_test.go"}, 4, envOf(nil))
	assert.False(t, ok)

	// 显式给了 -p：槽位池不接管，回落裸跑（否则路命令重复 -p，总并发失守）
	_, ok = planTestRun([]string{"go", "test", "-p", "2", "."}, 4, envOf(nil))
	assert.False(t, ok)
	_, ok = planTestRun([]string{"go", "test", "-p=2", "."}, 4, envOf(nil))
	assert.False(t, ok)

	// 包模式匹配不到：go list 失败即不注入
	_, ok = planTestRun([]string{"go", "test", "./no-such-dir/..."}, 4, envOf(nil))
	assert.False(t, ok)

	// 命令行已有 -ldflags：路命令不再注入
	plan, ok = planTestRun([]string{"go", "test", "-ldflags=-s", "."}, 4, envOf(nil))
	require.True(t, ok)
	assert.Equal(t, "", plan.ldflags)
}

func TestFormatSummaryTestbin(t *testing.T) {
	assert.Equal(t, "testrun: slots=1 -p=8 mem=? gocache_free=? residue=0 testbin=on parts=5",
		formatSummary(1, 8, 0, fsSpace{}, false, 0, "on", 5))
	assert.Equal(t, "testrun: slots=1 -p=8 mem=? gocache_free=? residue=0 testbin=busy",
		formatSummary(1, 8, 0, fsSpace{}, false, 0, "busy", 0), "非 on 不带 parts")
	assert.Equal(t, "testrun: slots=1 -p=8 mem=? gocache_free=? residue=0 testbin=off",
		formatSummary(1, 8, 0, fsSpace{}, false, 0, "off", 3), "off 即使给了 parts 也不带")
	assert.Equal(t, "testrun: slots=1 -p=8 mem=? gocache_free=? residue=0 testbin=on",
		formatSummary(1, 8, 0, fsSpace{}, false, 0, "on", 0), "体检模式只预判 on、无路数")
}

func TestCoordinateInjectedGoTest(t *testing.T) {
	// 接线级验证：go test 经 coordinate 走注入路——摘要标 on、产物落在缓存目录、退出码透传、
	// 锁释放。副作用全部圈进临时目录：槽位目录与缓存目录指向 TempDir，残留清理与磁盘回收关闭；
	// 内层 go test 以 -run 只跑一个既有用例，防递归。
	bin := t.TempDir()
	t.Setenv("TESTRUN_TESTBIN_DIR", bin)
	t.Setenv("TESTRUN_SLOTS_DIR", t.TempDir())
	t.Setenv("TESTRUN_RESIDUE_HOURS", "0")
	t.Setenv("TESTRUN_MIN_FREE", "0")

	var code int
	stdout, stderr := captureStdio(t, func() {
		code = coordinate([]string{"go", "test", "-short", "-run", "TestShouldSkip", "-count=1", "."}, false)
	})
	require.Equal(t, 0, code)
	assert.Contains(t, stderr, "testbin=on parts=1")
	assert.Contains(t, stdout, "ok  \tserver-api/testhelper/testrun")
	assert.FileExists(t, filepath.Join(bin, "testrun.test"), "注入 -o 后产物应落在缓存目录")
	assert.NoFileExists(t, filepath.Join(bin, ".lock"), "退出时应释放缓存锁")

	// 坏包夹在中间：坏包所在路出 [build failed]、其余路 ok，退出码 1，摘要仍为 on
	broken := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(broken, "go.mod"),
		[]byte("module example.com/broken\n\ngo 1.24\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(broken, "x.go"),
		[]byte("package broken\n\nfunc X() { undefined() }\n"), 0o600))
	t.Chdir(broken)
	stdout, stderr = captureStdio(t, func() {
		code = coordinate([]string{"go", "test", "-short", "-count=1", "."}, false)
	})
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "testbin=on parts=1")
	assert.Contains(t, stdout, "[build failed]")
	assert.NoFileExists(t, filepath.Join(bin, ".lock"))
}
