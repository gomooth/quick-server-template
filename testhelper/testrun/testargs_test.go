package main

import (
	"fmt"
	"path"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitTestArgs(t *testing.T) {
	got, ok := splitTestArgs([]string{"-short", "./...", "-count=1"})
	require.True(t, ok)
	assert.Equal(t, []string{"-short", "-count=1"}, got.flags)
	assert.Equal(t, []string{"./..."}, got.pkgs)
	assert.Empty(t, got.rest)

	got, ok = splitTestArgs([]string{"-run", "TestX", "./pkg/...", "-p", "2", "-ldflags", "-s -w"})
	require.True(t, ok)
	assert.Equal(t, []string{"-run", "TestX", "-p", "2", "-ldflags", "-s -w"}, got.flags)
	assert.Equal(t, []string{"./pkg/..."}, got.pkgs)
}

func TestSplitTestArgsFileList(t *testing.T) {
	_, ok := splitTestArgs([]string{"x_test.go"})
	assert.False(t, ok, "文件列表参数不注入")
}

func TestSplitTestArgsPassthrough(t *testing.T) {
	got, ok := splitTestArgs([]string{"./...", "--", "-test.v", "./not-a-pkg"})
	require.True(t, ok)
	assert.Equal(t, []string{"--", "-test.v", "./not-a-pkg"}, got.rest)
	assert.Equal(t, []string{"./..."}, got.pkgs)
}

func TestSplitTestArgsNoPackages(t *testing.T) {
	// {"-short"} → pkgs 空、ok=true（当前目录）
	got, ok := splitTestArgs([]string{"-short"})
	require.True(t, ok)
	assert.Equal(t, []string{"-short"}, got.flags)
	assert.Empty(t, got.pkgs)
	assert.Empty(t, got.rest)
}

func TestSplitTestArgsOptionalValueFlags(t *testing.T) {
	// -shuffle / -cover 带可选值（等号形式），./... 仍是包、不被当成旗标值
	got, ok := splitTestArgs([]string{"-shuffle", "./..."})
	require.True(t, ok)
	assert.Equal(t, []string{"-shuffle"}, got.flags)
	assert.Equal(t, []string{"./..."}, got.pkgs)

	got, ok = splitTestArgs([]string{"-cover", "./..."})
	require.True(t, ok)
	assert.Equal(t, []string{"-cover"}, got.flags)
	assert.Equal(t, []string{"./..."}, got.pkgs)
}

func TestExecNameOf(t *testing.T) {
	assert.Equal(t, "times", execNameOf("server-api/modules/system/openapi/times"))
	assert.Equal(t, "cmd", execNameOf("example.com/cmd/v2"), "版本元素末段取上一段（镜像 go test -c 产物名 mycmd.test/p.test/v2x.test）")
	assert.Equal(t, "p", execNameOf("example.com/p/v10"), "v10 是版本元素")
	assert.Equal(t, "v2x", execNameOf("example.com/p/v2x"), "v2x 不是版本元素")
	assert.Equal(t, "sqlite", execNameOf("modernc.org/sqlite"))
}

func TestIsVersionElement(t *testing.T) {
	assert.True(t, isVersionElement("v2"))
	assert.True(t, isVersionElement("v10"))
	assert.False(t, isVersionElement("v2x"), "含非数字不是版本元素")
	assert.False(t, isVersionElement("v0"), "首位 0 不是版本元素")
	assert.False(t, isVersionElement("vx"))
	assert.False(t, isVersionElement("v"))
	assert.False(t, isVersionElement("2"))
}

func TestPlanRoutes(t *testing.T) {
	// 包：a/svc, b/svc, c/svc, d/dao, e/dao, f/one, g/two（importPath 末段即键）
	routes := planRoutes(pkgsOf("a/svc", "b/svc", "c/svc", "d/dao", "e/dao", "f/one", "g/two"), 8)
	require.Len(t, routes, 3, "最大重名数 3 决定路数")
	// 不变量：任一路内键唯一；每包恰在一路；槽位和 ≤ 8；每路 ≥1；槽位按包数非升
	assert.LessOrEqual(t, sumSlots(routes), 8)
	assertRouteKeysUnique(t, routes)
	assert.ElementsMatch(t, allPkgs(routes), []string{"a/svc", "b/svc", "c/svc", "d/dao", "e/dao", "f/one", "g/two"})
	for _, r := range routes {
		assert.NotEmpty(t, r.pkgs, "每路至少 1 包")
	}
	assert.Equal(t, []int{6, 1, 1}, slotsOf(routes), "前 3 路各 1 槽，余槽逐个加给最大的路")
	assertSlotsNonIncreasing(t, routes)
	// 均衡：最大路 − 最小路 ≤ 1
	assert.LessOrEqual(t, maxLen(routes)-minLen(routes), 1)

	// 边界：无包返回 nil；p<1 视为 1
	assert.Nil(t, planRoutes(nil, 8))
	small := planRoutes(pkgsOf("a/svc", "b/svc", "c/svc", "d/dao", "e/dao", "f/one", "g/two"), 0)
	require.Len(t, small, 3)
	assert.Equal(t, []int{1, 0, 0}, slotsOf(small), "p<1 视为 1")
}

func TestPlanRoutesMoreRoutesThanP(t *testing.T) {
	// 10 个同名包、p=4 → 10 路；前 4 路各 1 槽，其余 0 槽（排队语义：slots=0 表示未获槽）
	paths := make([]string, 0, 10)
	for i := 0; i < 10; i++ {
		paths = append(paths, fmt.Sprintf("m/pkg%02d/svc", i))
	}
	routes := planRoutes(pkgsOf(paths...), 4)
	require.Len(t, routes, 10, "重名数 10 超过 p=4，仍拆满 10 路保证同路键唯一")
	assertRouteKeysUnique(t, routes)
	assert.Equal(t, []int{1, 1, 1, 1, 0, 0, 0, 0, 0, 0}, slotsOf(routes), "前 4 路各 1 槽，其余排队")
	assertSlotsNonIncreasing(t, routes)
	for _, r := range routes {
		require.Len(t, r.pkgs, 1)
	}
}

func TestListPackages(t *testing.T) {
	// go test 的用例进程 cwd 是包目录自身，相对 pattern 用 "."；生产行为不变
	// （coordinate 从仓根调用）。断言恰 1 项且 importPath 以 testhelper/testrun 结尾。
	got, err := listPackages([]string{"."})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.True(t, strings.HasSuffix(got[0].importPath, "testhelper/testrun"),
		"importPath 应以 testhelper/testrun 结尾: %s", got[0].importPath)
	assert.Equal(t, "main", got[0].name, "包名取 .Name 列")
}

func TestListPackagesError(t *testing.T) {
	_, err := listPackages([]string{"./no-such-dir/..."})
	require.Error(t, err)
}

// pkgsOf 以路径构造 pkgInfo 列表（包名取末段），用例不关心真实包名
func pkgsOf(paths ...string) []pkgInfo {
	out := make([]pkgInfo, 0, len(paths))
	for _, p := range paths {
		out = append(out, pkgInfo{importPath: p, name: path.Base(p)})
	}
	return out
}

// allPkgs 展平所有路的包清单
func allPkgs(routes []route) []string {
	var out []string
	for _, r := range routes {
		out = append(out, r.pkgs...)
	}
	return out
}

// slotsOf 依序取各路槽位数
func slotsOf(routes []route) []int {
	out := make([]int, 0, len(routes))
	for _, r := range routes {
		out = append(out, r.slots)
	}
	return out
}

// sumSlots 槽位总数
func sumSlots(routes []route) int {
	n := 0
	for _, r := range routes {
		n += r.slots
	}
	return n
}

// maxLen 最大路的包数
func maxLen(routes []route) int {
	n := 0
	for _, r := range routes {
		if len(r.pkgs) > n {
			n = len(r.pkgs)
		}
	}
	return n
}

// minLen 最小路的包数（无路返回 0）
func minLen(routes []route) int {
	if len(routes) == 0 {
		return 0
	}
	n := len(routes[0].pkgs)
	for _, r := range routes[1:] {
		if len(r.pkgs) < n {
			n = len(r.pkgs)
		}
	}
	return n
}

// assertRouteKeysUnique 断言任一路内产物键（execNameOf）唯一
func assertRouteKeysUnique(t *testing.T, routes []route) {
	t.Helper()
	for i, r := range routes {
		seen := make(map[string]bool, len(r.pkgs))
		for _, ip := range r.pkgs {
			key := execNameOf(ip)
			require.False(t, seen[key], "路 %d 内键 %s 重复", i, key)
			seen[key] = true
		}
	}
}

// assertSlotsNonIncreasing 断言槽位按包数非升（路已按包数降序）
func assertSlotsNonIncreasing(t *testing.T, routes []route) {
	t.Helper()
	for i := 1; i < len(routes); i++ {
		assert.LessOrEqual(t, routes[i].slots, routes[i-1].slots, "槽位应按包数非升（路 %d）", i)
	}
}
