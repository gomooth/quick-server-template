// 统一门契约守护：Makefile 的 gate / fmt-check / fmt 三目标构成格式与门禁的唯一口径
// （CI gate、pre-push、mooth release-template 都经 make gate 同构消费）。本守护锁定
// 契约形态：gate 单测步带 -count=1（读 git 索引的守护测试依赖它，缓存会回放旧结果）、
// fmt 与 fmt-check 文件集同源（GO_FILES）、gate 不复用开发态带缓存的 test-short。
package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/testhelper"
)

// targetRecipe 从 Makefile 文本截取指定目标的完整块（目标行 + recipe）：
// 以 (?m)^<name>: 定位，截到下一个顶层目标定义行（(?m)^[a-zA-Z][^\s=]*:\s*$，
// 变量赋值行不算目标）之前。
func targetRecipe(t *testing.T, mf, name string) string {
	t.Helper()

	loc := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `:`).FindStringIndex(mf)
	require.NotNil(t, loc, "Makefile 缺少目标 %s:", name)

	next := regexp.MustCompile(`(?m)^[a-zA-Z][^\s=]*:\s*$`).FindStringIndex(mf[loc[1]:])
	if next == nil {
		return mf[loc[0]:]
	}
	return mf[loc[0] : loc[1]+next[0]]
}

func TestMakefileGateContract(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	require.NoError(t, err)

	src, err := os.ReadFile(filepath.Join(root, "Makefile"))
	require.NoError(t, err)
	mf := string(src)

	gate := targetRecipe(t, mf, "gate") // 取 "gate:" 到下一个目标定义之间的行
	assert.Contains(t, gate, "-count=1", "gate 单测步须带 -count=1（读 git 索引的守护测试依赖它）")
	assert.Contains(t, mf, "\nfmt-check:")
	assert.Contains(t, targetRecipe(t, mf, "fmt"), "$(GO_FILES)")
	assert.Contains(t, targetRecipe(t, mf, "fmt-check"), "$(GO_FILES)")
	assert.NotContains(t, mf, "gate: fmt-check lint test-short", "test-short 开发态带缓存，不作门禁")
}

func TestCIGateCallsMakeGate(t *testing.T) {
	root, _ := testhelper.FindProjectRoot()
	b, _ := os.ReadFile(filepath.Join(root, ".gitlab-ci.yml"))
	ci := string(b)
	assert.Regexp(t, `(?m)^\s*- make gate\s*$`, ci)
	assert.NotRegexp(t, `(?m)^\s*- go test`, ci, "CI 不再手写测试命令")
	assert.NotRegexp(t, `(?m)^test:`, ci, "依赖 service 的 test job 已退役")
	assert.Regexp(t, `(?m)^stages:\s*\[gate,\s*build\]`, ci)
	assert.NotContains(t, ci, "services:", "CI 零 service")
}
