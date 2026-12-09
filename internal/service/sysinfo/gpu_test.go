// gpu_test.go nvidia-smi CSV 解析测试。
package sysinfo

import (
	"strings"
	"testing"
)

// TestParseNvidiaSMIOutput 两张卡：正常值 + N/A 字段都应按约定落表。
func TestParseNvidiaSMIOutput(t *testing.T) {
	out := "0, GPU-1111, NVIDIA GeForce RTX 4090, 550.54, 24564, 1024, 23540, 35, 4, 42, 30, 120.5, 450.0, 2100, 10500\n" +
		"1, GPU-2222, NVIDIA GeForce RTX 3080, 550.54, 10240, N/A, 10240, 0, 0, 30, [N/A], [N/A], [N/A], N/A, N/A\n"
	gpus, err := parseNvidiaSMIOutput(out)
	if err != nil {
		t.Fatalf(`解析 nvidia-smi 输出失败: %v`, err)
	}
	if len(gpus) != 2 {
		t.Fatalf(`应解析出两张卡，实际 %d`, len(gpus))
	}
	first := gpus[0]
	if first.Index != 0 || strings.Compare(first.UUID, `GPU-1111`) != 0 {
		t.Fatalf(`索引 / UUID 解析错误: %+v`, first)
	}
	if first.MemoryTotal != 24564*1024*1024 {
		t.Fatalf(`显存字节换算错误: %d`, first.MemoryTotal)
	}
	if first.Utilization != 35 || first.MemoryUtil != 4 || first.Temperature != 42 {
		t.Fatalf(`利用率 / 温度解析错误: %+v`, first)
	}
	if first.PowerDraw != 120.5 || first.PowerLimit != 450 || first.GraphicsClock != 2100 {
		t.Fatalf(`功耗 / 频率解析错误: %+v`, first)
	}
	second := gpus[1]
	if second.MemoryUsed != 0 || second.FanSpeed != 0 || second.PowerDraw != 0 || second.MemoryClock != 0 {
		t.Fatalf(`N/A 字段应落 0: %+v`, second)
	}
}

// TestParseNvidiaSMIOutputBadRow 字段不足应返回错误，不静默产出残缺 GPU。
func TestParseNvidiaSMIOutputBadRow(t *testing.T) {
	if _, err := parseNvidiaSMIOutput("0, GPU-1, RTX 4090\n"); err == nil {
		t.Fatalf(`字段不足应返回错误`)
	}
}
