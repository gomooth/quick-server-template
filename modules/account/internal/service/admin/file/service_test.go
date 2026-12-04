package file

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/global"
)

var hexNamePattern = regexp.MustCompile(`^[0-9a-f]+$`)

// TestMakeFilenameUniqueAndHex 文件名生成：idgen 十六进制形态、连续两次
// 不同（概率唯一→保证唯一）。
func TestMakeFilenameUniqueAndHex(t *testing.T) {
	require.NoError(t, global.InitIDGen(1))
	t.Cleanup(func() { global.ResetIDGenForTest() })

	s := &Service{}
	first := s.makeFilename()
	second := s.makeFilename()

	assert.Regexp(t, hexNamePattern, first, "文件名应为 idgen 十六进制形态")
	assert.Regexp(t, hexNamePattern, second)
	assert.NotEqual(t, first, second, "连续生成不应重名")
}
