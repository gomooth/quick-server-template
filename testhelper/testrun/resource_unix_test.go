//go:build darwin || linux

package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiskSpace(t *testing.T) {
	space, ok := diskSpace(os.TempDir())
	require.True(t, ok, "statfs 应成功")
	require.Greater(t, space.total, uint64(0))
	require.LessOrEqual(t, space.avail, space.total)
	_, ok = diskSpace("/no/such/path-xyz")
	require.False(t, ok, "不可达路径应返回未知")
}

func TestPidAlive(t *testing.T) {
	require.True(t, pidAlive(os.Getpid()), "本进程应判定存活")
	require.False(t, pidAlive(0), "pid=0 是进程组哨兵值，不得按存活计")
	require.False(t, pidAlive(-1), "负 pid 不探测，按不存活处理")
}

func TestRunChildSignalExitCode(t *testing.T) {
	// 子进程自尽于 TERM：外壳按 shell 惯例以 128+15 退出，而非 255
	require.Equal(t, 143, runChild([]string{"sh", "-c", "kill -TERM $$"}))
}
