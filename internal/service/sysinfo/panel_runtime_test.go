package sysinfo

// panel_runtime_test.go 主程序运行信息采集的语义：字段齐全、量纲合理、
// CPU 采样器可重复调用且单调不炸。

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPanelRuntimeFields(t *testing.T) {
	svc := SysInfoSvc
	info := svc.PanelRuntime()
	if info == nil {
		t.Fatal("应返回运行信息")
	}
	if strings.Compare(info.Version, ``) == 0 || strings.Compare(info.GoVersion, ``) == 0 || info.PID <= 0 {
		t.Fatalf("基础字段缺失: %+v", info)
	}
	if strings.Compare(info.OS, runtime.GOOS) != 0 || strings.Compare(info.Arch, runtime.GOARCH) != 0 {
		t.Fatalf("平台不符: %+v", info)
	}
	if info.UptimeSec < 0 || time.Now().Unix()-info.StartTime < 0 {
		t.Fatalf("启动时间 / 时长异常: %+v", info)
	}
	if info.Goroutines < 1 || info.Threads < 1 {
		t.Fatalf("goroutine / 线程数异常: %+v", info)
	}
	if info.HeapAlloc <= 0 || info.HeapSys < info.HeapAlloc {
		t.Fatalf("堆内存量纲异常: %+v", info)
	}
}

func TestPanelRuntimeCPUSampler(t *testing.T) {
	svc := SysInfoSvc
	first := svc.PanelRuntime()
	if first.CPUPercent < 0 {
		t.Fatalf("CPU 占用不应为负: %+v", first)
	}
	// 忙等一小段让 CPU 计数增长，第二次采样走增量分支且为正
	deadline := time.Now().Add(50 * time.Millisecond)
	for time.Now().Before(deadline) {
		_ = runtime.NumGoroutine()
	}
	second := svc.PanelRuntime()
	if second.CPUPercent < 0 {
		t.Fatalf("增量采样异常: %+v", second)
	}
}

func TestProcCPUParse(t *testing.T) {
	secs, ok := procCPUSeconds()
	if !ok {
		t.Skip(`非 Linux（无 /proc/self/stat），跳过解析断言`)
	}
	if secs < 0 {
		t.Fatalf("CPU 秒不应为负: %f", secs)
	}
}

func TestProcessRSS(t *testing.T) {
	rss := processRSSMB()
	if rss < 0 {
		t.Fatalf("RSS 不应为负: %f", rss)
	}
}
