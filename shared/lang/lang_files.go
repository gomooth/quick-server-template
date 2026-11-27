package lang

import "path/filepath"

// langFilesUnder 发现 base 下各模块的语言文件（<base>/<模块>/langs/*.json）。
// 语言标识取文件 base 名（与 storage/langs 约定一致）；目录不存在时返回空。
func langFilesUnder(base string) []string {
	files, err := filepath.Glob(filepath.Join(base, "*", "langs", "*.json"))
	if err != nil {
		return nil
	}
	return files
}
