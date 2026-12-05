package file

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/global"
	"server-api/testhelper"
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

// —— Base64 上传格式一致性（编码恒 jpeg，扩展名/类型须诚实） ——

// png1x1B64 动态生成的 1x1 PNG Base64（std image/png 编码，保证可解码）。
func png1x1B64(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// TestUploadPublicBase64PngGetsJpgExtension pictures 编码恒 jpeg：URL 扩展
// 名与落盘字节须与实际格式一致（曾保留 .png 扩展名装 JPEG 字节）。
func TestUploadPublicBase64PngGetsJpgExtension(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	require.NoError(t, err)
	t.Chdir(root) // storage 根为 CWD 相对路径，锚到仓根统一落盘位

	require.NoError(t, global.InitIDGen(1)) // 文件名 idgen 依赖（纯单测形态自初始化）
	url, err := new(Service).UploadPublicBase64(context.Background(), &Base64Request{
		Genre:    "pictures",
		Business: "articles",
		Filename: "logo.png",
		Format:   "image/png",
		Data:     png1x1B64(t),
	})
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(url, ".jpg"),
		"URL 扩展名应为 .jpg（编码恒 jpeg——.png 装 JPEG 字节是格式错位）")

	// 落盘断言：URL = /{storageRoot}/{business}/.../{name}（public 段不暴露
	// 到 URL），磁盘路径补回
	rel := strings.TrimPrefix(url, global.Config().Server.Resource.Host)
	rel = strings.TrimPrefix(rel, "/storage/")
	disk := filepath.Join("storage", "public", rel)
	body, err := os.ReadFile(disk)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(body), 3)
	require.Equal(t, []byte{0xFF, 0xD8, 0xFF}, body[:3], "落盘字节应为 JPEG 魔数")

	t.Cleanup(func() { _ = os.Remove(disk) })
}

// TestUploadPublicBase64NonPicturesRejected 非图片 Base64 上传必须显式
// 报错（曾经不落盘仍返回 URL——调用方拿到指向不存在文件的地址）。
func TestUploadPublicBase64NonPicturesRejected(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	require.NoError(t, err)
	t.Chdir(root)

	require.NoError(t, global.InitIDGen(1))
	_, err = new(Service).UploadPublicBase64(context.Background(), &Base64Request{
		Genre:    "videos",
		Business: "articles",
		Filename: "clip.mp4",
		Format:   "image/png",
		Data:     base64.StdEncoding.EncodeToString([]byte("fake-mp4")),
	})
	require.Error(t, err, "非 pictures 的 Base64 上传应显式报错（不得返回未写入的 URL）")
}
