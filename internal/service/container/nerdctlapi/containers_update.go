package nerdctlapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
)

// handleContainerUpdate 把 Docker 的容器在线更新请求翻译成 nerdctl update。
//
// Docker 的 UpdateConfig 字段按 cgroup / 重启策略组织；nerdctl update 使用
// 命令行参数，且只支持运行中的容器。这里只映射面板会下发的可热更新字段。
func handleContainerUpdate(w http.ResponseWriter, r *http.Request, ref string) {
	var cfg container.UpdateConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeDockerError(w, http.StatusBadRequest, `解析容器更新参数失败: `+err.Error())
		return
	}
	args := containerUpdateArgs(cfg)
	if len(args) > 0 {
		if _, err := run(r.Context(), append([]string{`update`}, append(args, ref)...)...); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{`Warnings`: []string{}})
}

func containerUpdateArgs(cfg container.UpdateConfig) []string {
	args := make([]string, 0, 16)
	res := cfg.Resources
	if res.NanoCPUs > 0 {
		args = append(args, `--cpus`, strconv.FormatFloat(float64(res.NanoCPUs)/1e9, 'f', -1, 64))
	}
	if res.Memory > 0 {
		args = append(args, `--memory`, strconv.FormatInt(res.Memory, 10))
	}
	if res.MemorySwap != 0 {
		args = append(args, `--memory-swap`, strconv.FormatInt(res.MemorySwap, 10))
	}
	if res.MemoryReservation > 0 {
		args = append(args, `--memory-reservation`, strconv.FormatInt(res.MemoryReservation, 10))
	}
	if res.CPUShares > 0 {
		args = append(args, `--cpu-shares`, strconv.FormatInt(res.CPUShares, 10))
	}
	if res.CPUQuota != 0 {
		args = append(args, `--cpu-quota`, strconv.FormatInt(res.CPUQuota, 10))
	}
	if res.CPUPeriod > 0 {
		args = append(args, `--cpu-period`, strconv.FormatInt(res.CPUPeriod, 10))
	}
	if strings.Compare(strings.TrimSpace(res.CpusetCpus), ``) != 0 {
		args = append(args, `--cpuset-cpus`, strings.TrimSpace(res.CpusetCpus))
	}
	if strings.Compare(strings.TrimSpace(res.CpusetMems), ``) != 0 {
		args = append(args, `--cpuset-mems`, strings.TrimSpace(res.CpusetMems))
	}
	if res.BlkioWeight > 0 {
		args = append(args, `--blkio-weight`, strconv.FormatUint(uint64(res.BlkioWeight), 10))
	}
	if res.PidsLimit != nil && *res.PidsLimit != 0 {
		args = append(args, `--pids-limit`, strconv.FormatInt(*res.PidsLimit, 10))
	}
	if policy := strings.TrimSpace(string(cfg.RestartPolicy.Name)); strings.Compare(policy, ``) != 0 {
		if strings.Compare(policy, `on-failure`) == 0 && cfg.RestartPolicy.MaximumRetryCount > 0 {
			policy = fmt.Sprintf(`on-failure:%d`, cfg.RestartPolicy.MaximumRetryCount)
		}
		args = append(args, `--restart`, policy)
	}
	return args
}
