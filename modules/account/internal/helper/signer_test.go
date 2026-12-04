package helper

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSignCanonicalIncludesNonce 签名规范串携带 nonce（字典排序拼接自动涵盖）：
// Global 表含 nonce 键、SignedText 含 nonce 值。
func TestSignCanonicalIncludesNonce(t *testing.T) {
	result := Sign("app-1", "secret-1", "1733360000", "nonce-abc-123",
		"/v1/demo", map[string]string{"k": "v"}, `{"x":1}`)

	require.NotNil(t, result)
	assert.Equal(t, "nonce-abc-123", result.Global["nonce"])
	assert.True(t, strings.Contains(result.SignedText, "nonce-abc-123"),
		"签名规范串应包含 nonce 值，实际 %q", result.SignedText)

	// nonce 变化 → 签名输出变化（防重放的密码学前提）
	other := Sign("app-1", "secret-1", "1733360000", "nonce-xyz-999",
		"/v1/demo", map[string]string{"k": "v"}, `{"x":1}`)
	assert.NotEqual(t, result.Signature, other.Signature, "不同 nonce 应产出不同签名")
}
