// 词条对拍守护：有 langs/ 子目录的模块，internal/ecode 码表
// 与 langs 词条双向对拍——码必有词条（漏登记 = 运行时静默降级成内建文案，
// X-Language 切换无效且无报警）、词条必有码（孤儿词条 = 死数据）。无 langs
// 目录的模块自动豁免——目录存在性即模块意图表达（词条化与否由模块自决）。
package archtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/testhelper"
)

// ecodeNewRe ecode 定义行（xerror 构造，首参即码；非字面量不匹配——守护只
// 保证字面量码的对拍完整性，与 mooth genapi ecode_link 同口径）。
var ecodeNewRe = regexp.MustCompile(`(?:NewWithMessage|NewWithHTTPStatus)\(\s*(\d+)`)

// scanEcodeFiles 扫码源文件集的字面量码表（码 → 内建文案行）。模块版与
// shared 版共用（模块传 internal/ecode/*.go，shared 传 shared/lang/*.go）。
// _test.go 非码表权威（fixture 字面量码构造不入对拍），跳过。
func scanEcodeFiles(t *testing.T, files []string) map[int]bool {
	t.Helper()
	codes := map[int]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", file, err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "//") {
				continue
			}
			if m := ecodeNewRe.FindStringSubmatch(line); m != nil {
				code, err := strconv.Atoi(m[1])
				if err != nil {
					continue
				}
				codes[code] = true
			}
		}
	}
	return codes
}

// scanModuleEcodes 扫模块 internal/ecode/*.go 的字面量码表（码 → 内建文案行）。
// internal/ecode 目录不存在返回空表（模块无 ecode 定义，词条→码方向的孤儿
// 判定仍适用）。
func scanModuleEcodes(t *testing.T, modDir string) map[int]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(modDir, "internal", "ecode", "*.go"))
	if err != nil {
		t.Fatalf("glob %s 失败: %v", modDir, err)
	}
	return scanEcodeFiles(t, files)
}

// scanModuleLangs 扫模块 langs/*.json 词条（语言 → 码集合）。
func scanModuleLangs(t *testing.T, modDir string) map[string]map[int]bool {
	t.Helper()
	entries := map[string]map[int]bool{}
	files, err := filepath.Glob(filepath.Join(modDir, "langs", "*.json"))
	if err != nil {
		t.Fatalf("glob %s 失败: %v", modDir, err)
	}
	for _, file := range files {
		lang := strings.TrimSuffix(filepath.Base(file), ".json")
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", file, err)
		}
		parsed := map[string]string{}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("解析 %s 失败（非合法 json 对象）: %v", file, err)
		}
		set := map[int]bool{}
		for key := range parsed {
			code, err := strconv.Atoi(key)
			if err != nil {
				t.Fatalf("%s 词条键 %q 非数字码（langs 键必须是 ecode 码数字串）: %v", file, key, err)
			}
			set[code] = true
		}
		entries[lang] = set
	}
	return entries
}

// consistencyErrors 双向对拍：码 → 每语言必有词条；词条码 → 必有 ecode 定义；
// langs 目录存在但零 json 词条文件（调用方已过滤无 langs 目录的模块）且码表
// 非空 → 全数静默降级，报错指路。
func consistencyErrors(module string, codes map[int]bool, langs map[string]map[int]bool) []string {
	var errs []string

	// 空 langs 目录（码表非空却无任何语言文件——误删 json/坏合并的典型形态）
	if len(langs) == 0 && len(codes) > 0 {
		errs = append(errs, module+": langs 目录无 json 词条文件（"+strconv.Itoa(len(codes))+" 个码全部静默降级——补建 langs/<语言>.json 并登记词条）")
		return errs
	}

	// 码 → 词条（漏登记 = 静默降级源头）
	for code := range codes {
		for lang, set := range langs {
			if !set[code] {
				errs = append(errs, module+": 码 "+strconv.Itoa(code)+" 缺 "+lang+" 词条（在 langs/"+lang+".json 补登记）")
			}
		}
	}
	// 词条 → 码（孤儿词条 = 死数据）
	for lang, set := range langs {
		for code := range set {
			if !codes[code] {
				errs = append(errs, module+": "+lang+" 词条 "+strconv.Itoa(code)+" 无 ecode 定义（孤儿词条）")
			}
		}
	}
	sort.Strings(errs)
	return errs
}

// TestLangEcodeConsistency 全仓模块词条对拍（有 langs/ 目录的模块才启用）。
func TestLangEcodeConsistency(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	if err != nil {
		t.Fatalf("find project root failed: %v", err)
	}
	modsDir := filepath.Join(root, "modules")
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		t.Fatalf("read modules dir failed: %v", err)
	}

	checked := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		modDir := filepath.Join(modsDir, e.Name())
		if _, err := os.Stat(filepath.Join(modDir, "langs")); err != nil {
			continue // 无 langs 目录 = 不走 lang 管线（account 先例），豁免
		}
		checked++
		errs := consistencyErrors(e.Name(), scanModuleEcodes(t, modDir), scanModuleLangs(t, modDir))
		if len(errs) > 0 {
			t.Errorf("模块 %s 码表与词条不一致:\n  %s", e.Name(), strings.Join(errs, "\n  "))
		}
	}
	if checked == 0 {
		t.Fatal("未扫到任何含 langs/ 的模块——守护失效（fixture 级问题，检查扫描逻辑）")
	}
}

// TestSharedLangEcodeConsistency 通用词条对拍：shared/lang 码表（msg.go
// 100xxx）↔ shared/lang/langs 词条双向 + 旧路径退役断言（回写
// storage/langs 不进加载管线，词条会静默丢——复活即红）。
func TestSharedLangEcodeConsistency(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	if err != nil {
		t.Fatalf("find project root failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "storage", "langs")); err == nil {
		t.Fatal("storage/langs 仍存在（词条已迁 shared/lang/langs，旧路径不进加载管线）")
	}
	files, err := filepath.Glob(filepath.Join(root, "shared", "lang", "*.go"))
	if err != nil {
		t.Fatalf("glob shared/lang 失败: %v", err)
	}
	codes := scanEcodeFiles(t, files)
	if len(codes) == 0 {
		t.Fatal("未扫到 shared/lang 码表——守护失效（fixture 级问题，检查扫描逻辑）")
	}
	langs := scanModuleLangs(t, filepath.Join(root, "shared", "lang"))
	errs := consistencyErrors("shared/lang", codes, langs)
	if len(errs) > 0 {
		t.Errorf("shared/lang 码表与词条不一致:\n  %s", strings.Join(errs, "\n  "))
	}
}

// TestConsistencyLogicDetects 守护逻辑自测（Review Focus #5）：漏词条与孤儿
// 词条两个方向都必须能红。TempDir 三 fixture：健康 / 码无词条 / 词条无码。
func TestConsistencyLogicDetects(t *testing.T) {
	writeFixture := func(t *testing.T, ecodeSrc string, langJSON string) (map[int]bool, map[string]map[int]bool) {
		t.Helper()
		dir := t.TempDir()
		if ecodeSrc != "" {
			if err := os.MkdirAll(filepath.Join(dir, "internal", "ecode"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "internal", "ecode", "ecode.go"), []byte(ecodeSrc), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if langJSON != "" {
			if err := os.MkdirAll(filepath.Join(dir, "langs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "langs", "zh-CN.json"), []byte(langJSON), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return scanModuleEcodes(t, dir), scanModuleLangs(t, dir)
	}

	const ecodeBoth = `package ecode

import "github.com/gomooth/xerror/xcode"

var A = xcode.NewWithMessage(600001, "甲")
var B = xcode.NewWithMessage(600002, "乙")
`
	const ecodeOne = `package ecode

import "github.com/gomooth/xerror/xcode"

var A = xcode.NewWithMessage(600001, "甲")
`

	t.Run("健康模块零错误", func(t *testing.T) {
		codes, langs := writeFixture(t, ecodeBoth, `{"600001": "甲", "600002": "乙"}`)
		assert.Empty(t, consistencyErrors("demo", codes, langs))
	})

	t.Run("码缺词条报错", func(t *testing.T) {
		codes, langs := writeFixture(t, ecodeBoth, `{"600001": "甲"}`)
		errs := consistencyErrors("demo", codes, langs)
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "600002")
		assert.Contains(t, errs[0], "zh-CN")
	})

	t.Run("孤儿词条报错", func(t *testing.T) {
		codes, langs := writeFixture(t, ecodeOne, `{"600001": "甲", "600009": "孤儿"}`)
		errs := consistencyErrors("demo", codes, langs)
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "600009")
		assert.Contains(t, errs[0], "孤儿词条")
	})

	t.Run("空 langs 目录报错", func(t *testing.T) {
		// langs/ 目录存在但零 json 文件：码表非空却全数静默降级（删光 json
		// 保留目录是守护能看见却放过的形态）
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "internal", "ecode"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "internal", "ecode", "ecode.go"), []byte(ecodeOne), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "langs"), 0o755); err != nil {
			t.Fatal(err)
		}
		errs := consistencyErrors("demo", scanModuleEcodes(t, dir), scanModuleLangs(t, dir))
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "langs")
		assert.Contains(t, errs[0], "静默降级")
	})

	t.Run("测试文件不入码表", func(t *testing.T) {
		// ecode 包的 _test.go（fixture 字面量码构造）不是码表权威——
		// 扫进对拍会以孤儿词条误红
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "internal", "ecode"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "internal", "ecode", "ecode.go"), []byte(ecodeOne), 0o644); err != nil {
			t.Fatal(err)
		}
		testSrc := `package ecode

import "github.com/gomooth/xerror/xcode"

var Fixture = xcode.NewWithMessage(600099, "fixture 码不应入表")
`
		if err := os.WriteFile(filepath.Join(dir, "internal", "ecode", "ecode_test.go"), []byte(testSrc), 0o644); err != nil {
			t.Fatal(err)
		}

		files, err := filepath.Glob(filepath.Join(dir, "internal", "ecode", "*.go"))
		require.NoError(t, err)
		require.Len(t, files, 2, "fixture 应含 ecode.go 与 ecode_test.go 两个文件")

		codes := scanEcodeFiles(t, files)
		assert.Contains(t, codes, 600001, "非测试文件的码正常入表")
		assert.NotContains(t, codes, 600099, "_test.go 的字面量码不入码表")
	})
}
