// gpu.go 宿主机 NVIDIA GPU 指标采集。
//
// 数据来源是 nvidia-smi 的 --query-gpu CSV 输出：不引入 CGO / NVML 依赖，
// 驱动正常时 Linux 与 Windows 都能直接读取；未安装 NVIDIA 驱动（命令不存在）
// 时静默返回空列表，不把「没有 GPU」当成采集失败塞进告警。
package sysinfo

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// gpuQueryTimeout nvidia-smi 查询超时：驱动卡死时不能拖住整个指标采集。
const gpuQueryTimeout = 5 * time.Second

// gpuQueryFields nvidia-smi 查询字段，顺序与 parseNvidiaSMIOutput 的列一一对应。
var gpuQueryFields = []string{
	`index`, `uuid`, `name`, `driver_version`,
	`memory.total`, `memory.used`, `memory.free`,
	`utilization.gpu`, `utilization.memory`,
	`temperature.gpu`, `fan.speed`,
	`power.draw`, `power.limit`,
	`clocks.current.graphics`, `clocks.current.memory`,
}

// gpuCommandRunner 执行 nvidia-smi 并返回合并输出（抽离便于测试替换）。
var gpuCommandRunner = func(path string) ([]byte, error) {
	args := []string{
		`--query-gpu=` + strings.Join(gpuQueryFields, `,`),
		`--format=csv,noheader,nounits`,
	}
	ctx, cancel := context.WithTimeout(context.Background(), gpuQueryTimeout)
	defer cancel()
	// #nosec G204 -- path 来自 findNvidiaSMI（PATH 解析或固定安装位置候选表），
	// 参数是固定查询字段，无外部输入
	return exec.CommandContext(ctx, path, args...).CombinedOutput()
}

// collectGPU 采集 NVIDIA GPU 指标；失败只追加告警，不影响其它指标。
func collectGPU(m *Metrics) {
	path := findNvidiaSMI()
	if strings.Compare(path, ``) == 0 {
		return
	}
	out, err := gpuCommandRunner(path)
	if err != nil {
		// 容器里带 nvidia-smi 但没有透传设备时也会走到这里，不算面板采集故障
		if strings.Contains(strings.ToLower(string(out)), `no devices were found`) {
			return
		}
		m.Warnings = append(m.Warnings, fmt.Sprintf(`GPU 指标采集失败：%v`, err))
		return
	}
	gpus, err := parseNvidiaSMIOutput(string(out))
	if err != nil {
		m.Warnings = append(m.Warnings, fmt.Sprintf(`GPU 指标解析失败：%v`, err))
		return
	}
	m.GPUs = gpus
}

// findNvidiaSMI 定位 nvidia-smi：优先 PATH，其次驱动默认安装目录。
// 找不到返回空串，表示宿主机没有可用的 NVIDIA 驱动。
func findNvidiaSMI() string {
	if path, err := exec.LookPath(`nvidia-smi`); err == nil {
		return path
	}
	candidates := []string{`/usr/bin/nvidia-smi`, `/usr/local/nvidia/bin/nvidia-smi`}
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		candidates = []string{}
		for _, env := range []string{`ProgramFiles`, `ProgramW6432`} {
			if root := strings.TrimSpace(os.Getenv(env)); strings.Compare(root, ``) != 0 {
				candidates = append(candidates,
					filepath.Join(root, `NVIDIA Corporation`, `NVSMI`, `nvidia-smi.exe`))
			}
		}
		if root := strings.TrimSpace(os.Getenv(`SystemRoot`)); strings.Compare(root, ``) != 0 {
			candidates = append(candidates, filepath.Join(root, `System32`, `nvidia-smi.exe`))
		}
	}
	for _, path := range candidates {
		// #nosec G703 -- 候选路径是 nvidia-smi 的固定安装位置（或 Windows
		// 固定环境变量拼接），不含外部输入
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ``
}

// parseNvidiaSMIOutput 解析 --format=csv,noheader,nounits 的输出。
// 字段允许为 [N/A] / N/A（老卡不支持功耗、风扇等），这类值按 0 处理。
func parseNvidiaSMIOutput(out string) ([]GPU, error) {
	reader := csv.NewReader(strings.NewReader(out))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	gpus := make([]GPU, 0, len(records))
	for line, record := range records {
		if len(record) == 0 || strings.Compare(strings.TrimSpace(strings.Join(record, ``)), ``) == 0 {
			continue
		}
		if len(record) < len(gpuQueryFields) {
			return nil, fmt.Errorf(`第 %d 行字段数不足：期望 %d，实际 %d`,
				line+1, len(gpuQueryFields), len(record))
		}
		gpu := GPU{
			Index:         parseGPUInt(record[0]),
			UUID:          strings.TrimSpace(record[1]),
			Name:          strings.TrimSpace(record[2]),
			DriverVersion: strings.TrimSpace(record[3]),
			MemoryTotal:   parseGPUBytes(record[4]),
			MemoryUsed:    parseGPUBytes(record[5]),
			MemoryFree:    parseGPUBytes(record[6]),
			Utilization:   parseGPUFloat(record[7]),
			MemoryUtil:    parseGPUFloat(record[8]),
			Temperature:   parseGPUFloat(record[9]),
			FanSpeed:      parseGPUFloat(record[10]),
			PowerDraw:     parseGPUFloat(record[11]),
			PowerLimit:    parseGPUFloat(record[12]),
			GraphicsClock: parseGPUFloat(record[13]),
			MemoryClock:   parseGPUFloat(record[14]),
		}
		gpus = append(gpus, gpu)
	}
	return gpus, nil
}

// parseGPUFloat 解析数值列；N/A 或空值返回 0。
func parseGPUFloat(raw string) float64 {
	value := strings.TrimSpace(raw)
	if strings.Compare(value, ``) == 0 || strings.EqualFold(value, `N/A`) || strings.EqualFold(value, `[N/A]`) {
		return 0
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return parsed
}

// parseGPUInt 解析整数列；N/A 或空值返回 0。
func parseGPUInt(raw string) int {
	value := strings.TrimSpace(raw)
	if strings.Compare(value, ``) == 0 || strings.EqualFold(value, `N/A`) || strings.EqualFold(value, `[N/A]`) {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

// parseGPUBytes 把 nvidia-smi 的 MiB 显存值换算成字节。
func parseGPUBytes(raw string) uint64 {
	mib := parseGPUFloat(raw)
	if mib <= 0 {
		return 0
	}
	return uint64(mib * 1024 * 1024)
}
