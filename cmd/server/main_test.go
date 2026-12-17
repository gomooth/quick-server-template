package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"server-api/internal/config"
)

// TestEnvFlagHelpListsKnownEnvs `-env` 帮助文案须列出环境标识合法取值表的
// 每个取值：文案是手抄的分组形态，取值表增删而文案未跟即红——部署者从
// `-h` 看到的合法值与启动校验的单一权威不得漂移。
func TestEnvFlagHelpListsKnownEnvs(t *testing.T) {
	for _, v := range config.KnownEnvValues() {
		assert.Contains(t, envFlagUsage, v, "-env 帮助文案应列出合法取值 %q", v)
	}
}
