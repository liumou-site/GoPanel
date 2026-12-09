package nerdctlapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// listSummary 通过 nerdctl ps + inspect 组装 Docker API 容器列表。
// 只取 ps -q 的 ID 再批量 inspect，避免解析 nerdctl ps 表格 / JSON 的字段差异。
func listSummary(all bool) ([]container.Summary, error) {
	args := []string{`ps`, `-q`}
	if all {
		args = append(args, `-a`)
	}
	out, err := run(context.Background(), args...)
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return []container.Summary{}, nil
	}
	inspectArgs := append([]string{`inspect`}, ids...)
	raw, err := run(context.Background(), inspectArgs...)
	if err != nil {
		return nil, err
	}
	var list []container.InspectResponse
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf(`解析 nerdctl inspect: %w`, err)
	}
	items := make([]container.Summary, 0, len(list))
	for i := range list {
		items = append(items, summaryOf(&list[i]))
	}
	return items, nil
}

func summaryOf(c *container.InspectResponse) container.Summary {
	out := container.Summary{
		ID:     c.ID,
		Names:  []string{`/` + strings.TrimPrefix(c.Name, `/`)},
		Image:  ``,
		State:  `unknown`,
		Status: ``,
		Mounts: c.Mounts,
	}
	if c.Config != nil {
		out.Image = c.Config.Image
		out.Labels = c.Config.Labels
	}
	if c.State != nil {
		out.State = c.State.Status
		out.Status = string(c.State.Status)
	}
	if t, err := time.Parse(time.RFC3339Nano, c.Created); err == nil {
		out.Created = t.Unix()
	}
	if c.NetworkSettings != nil {
		out.Ports = portSummaries(c.NetworkSettings.Ports)
	}
	return out
}

func portSummaries(ports network.PortMap) []container.PortSummary {
	out := make([]container.PortSummary, 0, len(ports))
	for p, bindings := range ports {
		pp, err := strconv.Atoi(p.Port())
		if err != nil || pp < 0 || pp > 65535 {
			continue
		}
		if len(bindings) == 0 {
			// #nosec G115 -- 已校验端口在 uint16 范围内。
			out = append(out, container.PortSummary{PrivatePort: uint16(pp), Type: string(p.Proto())})
			continue
		}
		for _, b := range bindings {
			hp, err := strconv.Atoi(b.HostPort)
			if err != nil || hp < 0 || hp > 65535 {
				continue
			}
			out = append(out, container.PortSummary{
				// #nosec G115 -- 已校验端口在 uint16 范围内。
				PrivatePort: uint16(pp), PublicPort: uint16(hp), Type: string(p.Proto()),
			})
		}
	}
	return out
}

func handleContainerList(w http.ResponseWriter, r *http.Request) {
	all := strings.Compare(r.URL.Query().Get(`all`), `1`) == 0 || strings.Compare(r.URL.Query().Get(`all`), `true`) == 0
	items, err := listSummary(all)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Docker API 的 status / name 过滤由上层自己也会做；这里兜底一个 status 过滤，
	// 避免 nerdctl 适配桥把已退出容器返回到“仅运行中”的列表。
	if status := r.URL.Query().Get(`filters`); strings.Compare(status, ``) != 0 {
		items = filterSummary(items, status)
	}
	writeJSON(w, http.StatusOK, items)
}

func filterSummary(items []container.Summary, raw string) []container.Summary {
	var f map[string]map[string]bool
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return items
	}
	want := f[`status`]
	if len(want) == 0 {
		return items
	}
	out := items[:0]
	for _, item := range items {
		if want[string(item.State)] {
			out = append(out, item)
		}
	}
	return out
}
