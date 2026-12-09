package nerdctlapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
)

// nerdctlStat 是 `nerdctl stats --format json` 的单行结构（值的口径是
// docker stats 的人类可读字符串，不是 Docker Engine API 的原始计数）。
type nerdctlStat struct {
	ID       string `json:"ID"`
	Name     string `json:"Name"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"`
	MemPerc  string `json:"MemPerc"`
	NetIO    string `json:"NetIO"`
	BlockIO  string `json:"BlockIO"`
	PIDs     string `json:"PIDs"`
}

func handleStats(w http.ResponseWriter, r *http.Request, ref string) {
	out, err := run(r.Context(), `stats`, `--no-stream`, `--format`, `json`, ref)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var stat nerdctlStat
	if err := json.Unmarshal(out, &stat); err != nil || strings.Compare(stat.ID, ``) == 0 {
		// 兼容 nerdctl 旧版本输出数组的情况。
		var list []nerdctlStat
		if jerr := json.Unmarshal(out, &list); jerr != nil || len(list) == 0 {
			writeDockerError(w, http.StatusInternalServerError, `解析 nerdctl stats 失败: `+errText(err, jerr))
			return
		}
		stat = list[0]
	}
	writeJSON(w, http.StatusOK, dockerStatsOf(stat))
}

func errText(errs ...error) string {
	for _, err := range errs {
		if err != nil {
			return err.Error()
		}
	}
	return ``
}

// dockerStatsOf 把 nerdctl 的百分比字符串翻译成 Docker Engine API 的计数结构，
// 让上层面板（按 docker stats 公式计算）仍然得到同样的 CPU / 内存百分比。
func dockerStatsOf(stat nerdctlStat) container.StatsResponse {
	cpuPct := parsePercent(stat.CPUPerc)
	memUsage, memLimit := parseMemUsage(stat.MemUsage)
	memPct := parsePercent(stat.MemPerc)
	if memLimit == 0 && memPct > 0 && memUsage > 0 {
		memLimit = uint64(float64(memUsage) / (memPct / 100))
	}
	cpuTotal := uint64(cpuPct * 1000)
	netRx, netTx := parseNetIO(stat.NetIO)
	return container.StatsResponse{
		ID:   stat.ID,
		Name: stat.Name,
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: cpuTotal},
			SystemUsage: 1000,
			OnlineCPUs:  1,
		},
		MemoryStats: container.MemoryStats{Usage: memUsage, Limit: memLimit},
		Networks: map[string]container.NetworkStats{
			`total`: {RxBytes: netRx, TxBytes: netTx},
		},
	}
}

// parseNetIO 解析 nerdctl stats 的 "1.2MB / 3.4MB" 累计收发字符串，
// 塞进 Docker 兼容的 Networks 字段，让上层仍按统一口径汇总。
func parseNetIO(s string) (uint64, uint64) {
	parts := strings.SplitN(s, `/`, 2)
	rx := parseSize(strings.TrimSpace(parts[0]))
	tx := uint64(0)
	if len(parts) == 2 {
		tx = parseSize(strings.TrimSpace(parts[1]))
	}
	return rx, tx
}

func parsePercent(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), `%`))
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// parseMemUsage 解析 "1.2MiB / 1.0GiB" 的两段容量。单位按 docker stats 的
// 二进制口径（KiB/MiB/GiB/TiB）换算为字节。
func parseMemUsage(s string) (uint64, uint64) {
	parts := strings.SplitN(s, `/`, 2)
	usage := parseSize(strings.TrimSpace(parts[0]))
	limit := uint64(0)
	if len(parts) == 2 {
		limit = parseSize(strings.TrimSpace(parts[1]))
	}
	return usage, limit
}

func parseSize(s string) uint64 {
	s = strings.TrimSpace(s)
	if strings.Compare(s, ``) == 0 || strings.Compare(s, `0B`) == 0 {
		return 0
	}
	units := []struct {
		suffix string
		mul    float64
	}{
		{`TiB`, 1 << 40}, {`GiB`, 1 << 30}, {`MiB`, 1 << 20}, {`KiB`, 1 << 10},
		{`TB`, 1e12}, {`GB`, 1e9}, {`MB`, 1e6}, {`KB`, 1e3}, {`B`, 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			num := strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			v, _ := strconv.ParseFloat(num, 64)
			return uint64(v * u.mul)
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return uint64(v)
}
