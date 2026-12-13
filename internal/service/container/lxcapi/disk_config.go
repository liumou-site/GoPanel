// disk_config.go LXC 容器配置解析与 rootfs 配置改写。
package lxcapi

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func rootfsSpec(cfg containerConfig) (string, string) {
	raw := strings.TrimSpace(cfg.values[`lxc.rootfs.path`])
	raw = strings.Trim(raw, `"'`)
	if strings.Compare(raw, ``) == 0 {
		return ``, ``
	}
	idx := strings.Index(raw, `:`)
	if idx <= 0 {
		return `dir`, raw
	}
	kind := strings.ToLower(strings.TrimSpace(raw[:idx]))
	path := strings.TrimSpace(raw[idx+1:])
	return kind, path
}

func readContainerConfigAt(dir string) containerConfig {
	cfg := containerConfig{values: map[string]string{}}
	// #nosec G304 -- 路径由固定暂存目录与内部生成的容器名拼接。
	b, err := os.ReadFile(filepath.Join(dir, `config`))
	if err != nil {
		return cfg
	}
	return parseContainerConfig(b)
}

func parseContainerConfig(b []byte) containerConfig {
	cfg := containerConfig{values: map[string]string{}}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == `` || strings.HasPrefix(line, `#`) {
			continue
		}
		kv := strings.SplitN(line, `=`, 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		cfg.values[k] = v
		switch {
		case strings.HasPrefix(k, `lxc.net.`):
			parts := strings.Split(k, `.`)
			if len(parts) >= 4 {
				idx, err := strconv.Atoi(parts[2])
				if err == nil {
					for len(cfg.nets) <= idx {
						cfg.nets = append(cfg.nets, map[string]string{})
					}
					cfg.nets[idx][strings.Join(parts[3:], `.`)] = strings.Trim(v, `"'`)
				}
			}
		case k == `lxc.environment`:
			cfg.env = append(cfg.env, v)
		case k == `lxc.mount.entry`:
			cfg.mounts = append(cfg.mounts, v)
		}
	}
	return cfg
}

func rewriteRootfsConfig(path, rootfs, name string) error {
	// #nosec G304 -- 路径由固定 LXC 目录与已校验容器名拼接。
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	seenRoot, seenName := false, false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, `#`) {
			continue
		}
		key, _, ok := strings.Cut(trim, `=`)
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case `lxc.rootfs.path`:
			lines[i] = `lxc.rootfs.path = ` + rootfs
			seenRoot = true
		case `lxc.uts.name`:
			lines[i] = `lxc.uts.name = ` + name
			seenName = true
		}
	}
	if !seenRoot {
		lines = append(lines, `lxc.rootfs.path = `+rootfs)
	}
	if !seenName {
		lines = append(lines, `lxc.uts.name = `+name)
	}
	data := []byte(strings.Join(lines, "\n"))
	return os.WriteFile(path, data, 0o640) // #nosec G306,G703 -- LXC 配置默认 0640，路径由已校验容器名拼接。
}
