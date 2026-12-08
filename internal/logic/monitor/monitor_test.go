package monitor

import (
	"testing"
	"time"
)

// 快照→摘要映射为纯函数单测；StatusSummary 本体含 Redis 依赖（GetRealtimeMetrics），
// 与 realtime_metrics 等仓库先例一致，不在单测中触达 g.Redis()。

// TestBuildStatusSummaryFromSnapshotNil 服务刚启动、采集器尚未产出首个快照：
// Available=false 且各指标为零值
func TestBuildStatusSummaryFromSnapshotNil(t *testing.T) {
	res := buildStatusSummaryFromSnapshot(nil)
	if res.Available {
		t.Error("Available = true, want false when no snapshot")
	}
	if res.CpuPercent != 0 || res.MemPercent != 0 || res.MemUsedMB != 0 || res.MemTotalMB != 0 ||
		res.NetSentPerSec != 0 || res.NetRecvPerSec != 0 {
		t.Errorf("metrics should be zero-valued without snapshot, got %+v", res)
	}
	if res.CollectedAt != nil {
		t.Errorf("CollectedAt = %v, want nil without snapshot", res.CollectedAt)
	}
}

// TestBuildStatusSummaryFromSnapshot 已有快照时字段映射完整正确
func TestBuildStatusSummaryFromSnapshot(t *testing.T) {
	ts := time.Date(2026, 12, 6, 10, 30, 0, 0, time.Local)
	res := buildStatusSummaryFromSnapshot(&SystemMetricsSnapshot{
		Timestamp: ts,
		CPU:       CPUMetrics{Percent: 37.5, CoreCount: 8},
		Memory:    MemoryMetrics{TotalMB: 16384, UsedMB: 8192, AvailableMB: 8192, UsedPercent: 50},
		Disk:      DiskMetrics{TotalGB: 500, UsedGB: 250, UsedPercent: 50},
		Network:   NetworkMetrics{BytesSentPerSec: 1024, BytesRecvPerSec: 4096},
	})
	if !res.Available {
		t.Fatal("Available = false, want true with snapshot")
	}
	if res.CpuPercent != 37.5 {
		t.Errorf("CpuPercent = %v, want 37.5", res.CpuPercent)
	}
	if res.MemPercent != 50 || res.MemUsedMB != 8192 || res.MemTotalMB != 16384 {
		t.Errorf("memory fields = (%v, %v, %v), want (50, 8192, 16384)", res.MemPercent, res.MemUsedMB, res.MemTotalMB)
	}
	if res.NetSentPerSec != 1024 || res.NetRecvPerSec != 4096 {
		t.Errorf("network fields = (%v, %v), want (1024, 4096)", res.NetSentPerSec, res.NetRecvPerSec)
	}
	if res.CollectedAt == nil || res.CollectedAt.Timestamp() != ts.Unix() {
		t.Errorf("CollectedAt = %v, want unix %d", res.CollectedAt, ts.Unix())
	}
}
