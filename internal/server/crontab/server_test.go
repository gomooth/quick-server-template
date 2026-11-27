package crontab

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"

	"server-api/internal/global"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain 统一初始化测试环境（失败落库需 platform DB）。
func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip crontab tests: setup failed: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestFailedSaverForBindsJobName jobName 前置修复（production-ready item 4）：
// failedSaverFor(name) 闭包覆盖 pkg %T 常量缺陷——failed_jobs 落库 JobName
// 为绑定的真名而非 "crontab.funcJob"。
func TestFailedSaverForBindsJobName(t *testing.T) {
	db, err := global.Database().Get("platform")
	require.NoError(t, err)

	s := New(context.Background()).(*server)
	fn := s.failedSaverFor("test.fail-job")
	require.NotNil(t, fn)

	// pkg wrapper 以 %T 传入的常量名应被闭包覆盖
	fn(context.Background(), "crontab.funcJob", nil, errors.New("boom"))

	var jobName string
	require.NoError(t, db.Table("failed_jobs").Select("job_name").Order("id DESC").Limit(1).Scan(&jobName).Error)
	assert.Equal(t, "test.fail-job", jobName, "落库应为闭包绑定的任务名而非 %T 常量")

	// 测试数据自清理
	db.Exec("DELETE FROM failed_jobs WHERE job_name = ?", "test.fail-job")
}
