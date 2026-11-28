package crontab

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 本文件为纯单测：四个用例全用 fake tryLock / fake 计数闭包（包级注入缝
// 替换 + t.Cleanup 复位），不触碰真实 Redis/DB（默认档纪律）。

// execRecord 计数闭包捕获的一条打点。
type execRecord struct {
	name    string
	outcome string
}

// fakeSeams 替换包级注入缝 tryLock/cronExecAdd 并登记复位（全局态纪律）。
func fakeSeams(t *testing.T, lock tryLockFunc, counts *[]execRecord) {
	t.Helper()

	savedTry, savedAdd := tryLock, cronExecAdd
	tryLock = lock
	cronExecAdd = func(name, outcome string) { *counts = append(*counts, execRecord{name: name, outcome: outcome}) }
	t.Cleanup(func() { tryLock, cronExecAdd = savedTry, savedAdd })
}

// fakeCronJob 记录执行次数的假 inner（cron.Job）。fn 非 nil 时在 Run 内
// 调用——模拟错误轮的 outcome 标记等。
type fakeCronJob struct {
	calls int
	fn    func()
}

func (f *fakeCronJob) Run() {
	f.calls++
	if f.fn != nil {
		f.fn()
	}
}

// TestLockedJobRunsAndCounts 拿到锁：inner 执行、release 被调、
// 指标计数 outcome=success。
func TestLockedJobRunsAndCounts(t *testing.T) {
	var counts []execRecord
	var released int
	fakeSeams(t, func(name string) (func(), bool, error) {
		assert.Equal(t, "unit.locked-job", name, "tryLock 应收到任务名")
		return func() { released++ }, true, nil
	}, &counts)

	s := New(context.Background()).(*server)
	inner := &fakeCronJob{}

	j := s.decorate("unit.locked-job", inner)
	require.NotNil(t, j)
	j.Run()

	assert.Equal(t, 1, inner.calls, "拿到锁后 inner 应执行一次")
	assert.Equal(t, 1, released, "执行完成后 release 应被调用")
	require.Len(t, counts, 1, "真实执行应计数一次")
	assert.Equal(t, execRecord{name: "unit.locked-job", outcome: outcomeSuccess}, counts[0])
}

// TestLockedJobSkipsWhenHeld 锁被他持（ok=false, err=nil）：inner 不执行、
// 无计数、无 release——外层位置保证跳过轮不进 pkg 执行统计。
func TestLockedJobSkipsWhenHeld(t *testing.T) {
	var counts []execRecord
	var released int
	fakeSeams(t, func(string) (func(), bool, error) {
		return func() { released++ }, false, nil
	}, &counts)

	s := New(context.Background()).(*server)
	inner := &fakeCronJob{}

	s.decorate("unit.held-job", inner).Run()

	assert.Zero(t, inner.calls, "锁被他持时 inner 不应执行")
	assert.Zero(t, released, "未拿到锁不应调用 release")
	assert.Empty(t, counts, "跳过轮不应计数（pkg 执行统计同样不触发——外层位置保证）")
}

// TestLockedJobRunsWhenLockerUnavailable locker 不可用（err 分支）：
// inner 照跑、照常计数。
func TestLockedJobRunsWhenLockerUnavailable(t *testing.T) {
	var counts []execRecord
	fakeSeams(t, func(string) (func(), bool, error) {
		return nil, false, errors.New("locker is disabled")
	}, &counts)

	s := New(context.Background()).(*server)
	inner := &fakeCronJob{}

	s.decorate("unit.nolock-job", inner).Run()

	assert.Equal(t, 1, inner.calls, "locker 不可用时应无锁照跑")
	require.Len(t, counts, 1, "照跑轮应计数")
	assert.Equal(t, execRecord{name: "unit.nolock-job", outcome: outcomeSuccess}, counts[0])
}

// TestLockedJobCountsErrorOutcome 错误轮计数 outcome=error。
// cron.Job.Run() 无返回值、错误在 pkg 链内消化——错误结果经失败落库回调
// 通道（生产路径 failedSaver→markJobError）标记，此处以同款标记模拟错误轮。
func TestLockedJobCountsErrorOutcome(t *testing.T) {
	var counts []execRecord
	var released int
	fakeSeams(t, func(string) (func(), bool, error) {
		return func() { released++ }, true, nil
	}, &counts)

	s := New(context.Background()).(*server)
	inner := &fakeCronJob{fn: func() { s.markJobError("unit.err-job") }}

	s.decorate("unit.err-job", inner).Run()

	assert.Equal(t, 1, inner.calls, "错误轮 inner 应执行")
	assert.Equal(t, 1, released, "错误轮 release 仍应调用（defer 语义）")
	require.Len(t, counts, 1, "错误轮应计数一次")
	assert.Equal(t, execRecord{name: "unit.err-job", outcome: outcomeError}, counts[0])

	// 紧随的干净轮应重新计 success：begin 每轮重置，错误标记不跨轮残留
	s.decorate("unit.err-job", &fakeCronJob{}).Run()
	require.Len(t, counts, 2)
	assert.Equal(t, execRecord{name: "unit.err-job", outcome: outcomeSuccess}, counts[1])
}
