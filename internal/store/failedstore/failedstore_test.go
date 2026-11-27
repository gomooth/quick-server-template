package failedstore_test

import (
	"context"
	"log"
	"os"
	"testing"

	"server-api/internal/global"
	"server-api/internal/store/failedstore"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip failedstore tests: db unavailable: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestSaveJobFailureRoundtrip 验证失败任务记录写入（表行为级验证，模型不导出）。
func TestSaveJobFailureRoundtrip(t *testing.T) {
	db, err := global.Database().Get("platform")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(failedstore.MigrateModels()...))

	ctx := context.Background()
	in := failedstore.JobFailure{
		Name:    "test-job",
		Args:    `["k:v"]`,
		Payload: `{"code":1}`,
		Errors:  "boom",
	}
	require.NoError(t, failedstore.SaveJobFailure(ctx, db, in))

	var name, errs string
	var handled bool
	row := db.Table("failed_jobs").Where("job_name = ?", "test-job").
		Select("job_name", "errors", "handled").Row()
	require.NoError(t, row.Scan(&name, &errs, &handled))
	assert.Equal(t, "test-job", name)
	assert.Equal(t, "boom", errs)
	assert.False(t, handled, "新失败记录应为未处理态")
}

// TestSaveListenerFailureRoundtrip 验证失败消费记录写入。
func TestSaveListenerFailureRoundtrip(t *testing.T) {
	db, err := global.Database().Get("platform")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(failedstore.MigrateModels()...))

	ctx := context.Background()
	in := failedstore.ListenerFailure{
		Group:   "test-group",
		Topic:   "test-topic",
		Msg:     "hello",
		Payload: `{"code":1}`,
		Reason:  "handler panic",
	}
	require.NoError(t, failedstore.SaveListenerFailure(ctx, db, in))

	var group, topic, reason string
	row := db.Table("failed_listeners").Where("consume_group = ? AND topic = ?", "test-group", "test-topic").
		Select("consume_group", "topic", "failed_reason").Row()
	require.NoError(t, row.Scan(&group, &topic, &reason))
	assert.Equal(t, "test-group", group)
	assert.Equal(t, "test-topic", topic)
	assert.Equal(t, "handler panic", reason)
}
