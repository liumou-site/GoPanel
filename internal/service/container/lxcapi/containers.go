package lxcapi

import (
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
)

func handleContainerList(w http.ResponseWriter, r *http.Request) {
	all := strings.Compare(r.URL.Query().Get(`all`), `1`) == 0 || strings.Compare(r.URL.Query().Get(`all`), `true`) == 0
	names, err := listNames(all)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, `列出 LXC 容器失败: `+err.Error())
		return
	}
	// 补齐数字 ID；只有全量列表才清理已删除容器映射，避免只列运行中时误删停止容器的 ID。
	_, _ = ensureContainerIDs(names)
	if all {
		_ = pruneContainerIDs(names)
	}
	items := make([]container.Summary, 0, len(names))
	for _, name := range names {
		items = append(items, summaryOf(name))
	}
	writeJSON(w, http.StatusOK, items)
}

func summaryOf(name string) container.Summary {
	_, running, paused, _ := containerState(name)
	cfg := readContainerConfig(name)
	imgName, imgID := imageInfo(name, cfg)
	state := container.StateExited
	if running {
		state = container.StateRunning
	}
	if paused {
		state = container.StatePaused
	}
	created := int64(0)
	// #nosec G304 G703 -- 固定 LXC 目录 + 容器名，容器名来自引擎列表。
	if fi, err := os.Stat(filepath.Join(lxcPath(), name, `config`)); err == nil {
		created = fi.ModTime().Unix()
	}
	labels := containerLabels(cfg)
	labels[`lxc.name`] = name
	labels[`lxc.template`] = cfg.values[`lxc.template`]
	if id, err := containerID(name); err == nil && id > 0 {
		labels[`gopanel.id`] = strconv.FormatInt(id, 10)
	}
	return container.Summary{
		ID:      name,
		Names:   []string{`/` + name},
		Image:   imgName,
		ImageID: imageIDText(imgName, imgID),
		Created: created,
		State:   state,
		Status:  statusText(state),
		Labels:  labels,
		NetworkSettings: &container.NetworkSettingsSummary{
			Networks: endpointSettings(name, cfg),
		},
		Mounts: mountPoints(cfg),
	}
}

func endpointSettings(name string, cfg containerConfig) map[string]*network.EndpointSettings {
	networks := map[string]*network.EndpointSettings{}
	ips := containerIPs(name)
	for i, n := range cfg.nets {
		link := n[`link`]
		if strings.Compare(link, ``) == 0 {
			link = fmt.Sprintf(`eth%d`, i)
		}
		es := &network.EndpointSettings{NetworkID: link, EndpointID: name}
		if i < len(ips) {
			if addr, err := netip.ParseAddr(ips[i]); err == nil {
				es.IPAddress = addr
				es.IPPrefixLen = 24
			}
		}
		networks[link] = es
	}
	return networks
}

func statusText(state container.ContainerState) string {
	switch state {
	case container.StateRunning:
		return `Running`
	case container.StatePaused:
		return `Paused`
	case container.StateExited:
		return `Stopped`
	default:
		return string(state)
	}
}

func inspectOf(name string) container.InspectResponse {
	status, running, paused, pid := containerState(name)
	cfg := readContainerConfig(name)
	created := time.Time{}
	// #nosec G304 G703 -- 固定 LXC 目录 + 容器名，容器名来自引擎列表。
	if fi, err := os.Stat(filepath.Join(lxcPath(), name, `config`)); err == nil {
		created = fi.ModTime()
	}
	state := &container.State{Status: container.ContainerState(status), Running: running, Paused: paused, Pid: pid}
	if running {
		state.Status = container.StateRunning
	}
	if paused {
		state.Status = container.StatePaused
	}
	if !running && !paused {
		state.Status = container.StateExited
	}
	env := append([]string{}, cfg.env...)
	if v := cfg.values[`lxc.init.cmd`]; strings.Compare(v, ``) != 0 {
		env = append(env, `LXC_INIT_CMD=`+v)
	}
	imgName, imgID := imageInfo(name, cfg)
	labels := containerLabels(cfg)
	labels[`lxc.name`] = name
	labels[`lxc.template`] = cfg.values[`lxc.template`]
	if dir := containerDiskDir(name); strings.Compare(dir, ``) != 0 {
		labels[containerdata.LabelLXCDiskDir] = dir
	}
	if id, err := containerID(name); err == nil && id > 0 {
		labels[`gopanel.id`] = strconv.FormatInt(id, 10)
	}
	return container.InspectResponse{
		ID:       name,
		Created:  created.Format(time.RFC3339Nano),
		Path:     `/sbin/init`,
		State:    state,
		Image:    imageIDText(imgName, imgID),
		Name:     `/` + name,
		Driver:   `lxc`,
		Platform: `linux`,
		Mounts:   mountPoints(cfg),
		Config: &container.Config{
			Hostname: cfg.values[`lxc.uts.name`],
			Image:    imgName,
			Labels:   labels,
			Env:      env,
		},
		NetworkSettings: &container.NetworkSettings{
			Ports:    network.PortMap{},
			Networks: endpointSettings(name, cfg),
		},
		HostConfig: resourceHostConfig(cfg),
	}
}

func mountPoints(cfg containerConfig) []container.MountPoint {
	out := make([]container.MountPoint, 0, len(cfg.mounts))
	for _, entry := range cfg.mounts {
		fields := strings.Fields(entry)
		if len(fields) < 2 {
			continue
		}
		mp := container.MountPoint{
			Type:        mount.TypeBind,
			Source:      fields[0],
			Destination: fields[1],
			RW:          true,
		}
		if len(fields) >= 4 {
			opts := strings.Split(fields[3], `,`)
			for _, opt := range opts {
				if strings.Compare(opt, `ro`) == 0 {
					mp.RW = false
				}
			}
		}
		out = append(out, mp)
	}
	return out
}
