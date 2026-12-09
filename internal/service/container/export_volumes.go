// export_volumes.go 挂载 / 设备 / ulimit 的 compose 转换。
package container

import (
	"fmt"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
)

// buildVolumes 转换挂载：命名卷 / 绑定挂载带可选项，tmpfs 单列。
// 转换优先使用 Mounts（语义完整），缺失时回退解析 Binds 字符串。
func buildVolumes(hc *container.HostConfig, warnings *[]string) (volumes, tmpfs []string) {
	specs := hc.Mounts
	if len(specs) == 0 && len(hc.Binds) > 0 {
		*warnings = append(*warnings, `容器由旧版 API 创建（无 Mounts 明细），挂载已按 Binds 原样导出`)
		for _, b := range hc.Binds {
			if src, dst, ok := strings.Cut(b, `:`); ok && strings.Compare(src, ``) != 0 {
				target := dst
				if i := strings.Index(target, `:`); i >= 0 {
					target = target[:i]
				}
				volumes = append(volumes, src+`:`+target)
			}
		}
	}
	for i := range specs {
		m := &specs[i]
		switch m.Type {
		case mount.TypeTmpfs:
			tmpfs = append(tmpfs, tmpfsSpec(m))
		case mount.TypeBind:
			volumes = append(volumes, shortVolume(m, true))
			*warnings = append(*warnings, fmt.Sprintf(
				`绑定挂载 %s 保留了宿主机绝对路径，跨主机部署前请确认路径存在`, m.Source))
		case mount.TypeVolume:
			volumes = append(volumes, shortVolume(m, false))
		default:
			volumes = append(volumes, shortVolume(m, false))
			*warnings = append(*warnings, fmt.Sprintf(
				`挂载类型 %s（%s）无法在新版 compose 中等价表达，已按卷语法导出`, m.Type, m.Target))
		}
	}
	sort.Strings(volumes)
	sort.Strings(tmpfs)
	return volumes, tmpfs
}

// applyVolumeDecls 把命名卷补进顶层 volumes 声明（external，避免重建时新建空卷丢数据）。
// compose 要求 services.*.volumes 引用的命名卷必须有顶层声明，否则 `compose config` 直接报错。
func applyVolumeDecls(file *ComposeFile, hc *container.HostConfig, warnings *[]string) {
	names := []string{}
	if hc == nil {
		return
	}
	for i := range hc.Mounts {
		m := &hc.Mounts[i]
		if strings.Compare(string(m.Type), string(mount.TypeVolume)) == 0 && strings.Compare(m.Source, ``) != 0 {
			names = append(names, m.Source)
		}
	}
	// 无 Mounts 明细时从 Binds 里挑出非路径来源（命名卷）
	if len(names) == 0 {
		for _, b := range hc.Binds {
			src, _, ok := strings.Cut(b, `:`)
			if ok && strings.Compare(src, ``) != 0 && !strings.HasPrefix(src, `/`) &&
				!strings.HasPrefix(src, `.`) && !strings.HasPrefix(src, `~`) {
				names = append(names, src)
			}
		}
	}
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	file.Volumes = map[string]*ComposeVol{}
	for _, name := range names {
		file.Volumes[name] = &ComposeVol{External: true, Name: name}
	}
	*warnings = append(*warnings, fmt.Sprintf(
		`命名卷 %s 已声明为 external，目标主机需先存在同名卷（或改为普通卷以自动创建）`,
		strings.Join(names, `、`)))
}

// shortVolume 生成「source:target[:ro]」短语法。
func shortVolume(m *mount.Mount, isBind bool) string {
	spec := m.Source + `:` + m.Target
	if !isBind && m.VolumeOptions != nil && !m.VolumeOptions.NoCopy {
		return spec
	}
	if m.ReadOnly {
		spec += `:ro`
	}
	return spec
}

// tmpfsSpec 生成 tmpfs 挂载串（target:size=…,mode=…）。
func tmpfsSpec(m *mount.Mount) string {
	spec := m.Target
	opts := []string{}
	if o := m.TmpfsOptions; o != nil {
		if o.SizeBytes > 0 {
			opts = append(opts, `size=`+byteSize(o.SizeBytes))
		}
		if o.Mode != 0 {
			// 引擎侧已把 mode 归一化为十进制（1777 → 1023），按低 12 位八进制回写，
			// 与 docker run --tmpfs ...,mode=1777 的原始语义一致。
			opts = append(opts, `mode=`+fmt.Sprintf(`%o`, uint32(o.Mode)&0o7777))
		}
		for _, kv := range o.Options {
			opts = append(opts, strings.Join(kv, `=`))
		}
	}
	if len(opts) > 0 {
		spec += `:` + strings.Join(opts, `,`)
	}
	return spec
}

// buildDevices 转换设备映射为「宿主设备:容器设备[:权限]」。
func buildDevices(devices []container.DeviceMapping) []string {
	if len(devices) == 0 {
		return nil
	}
	out := make([]string, 0, len(devices))
	for _, d := range devices {
		spec := d.PathOnHost + `:` + d.PathInContainer
		if strings.Compare(d.CgroupPermissions, ``) != 0 {
			spec += `:` + d.CgroupPermissions
		}
		out = append(out, spec)
	}
	sort.Strings(out)
	return out
}

// buildUlimits 转换 ulimit：
// soft 与 hard 相等时用单个数值（compose 会按标量解析），否则用「soft:hard」。
func buildUlimits(limits []*container.Ulimit) map[string]string {
	if len(limits) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, u := range limits {
		if u == nil {
			continue
		}
		if u.Soft == u.Hard {
			out[u.Name] = fmt.Sprintf(`%d`, u.Soft)
			continue
		}
		out[u.Name] = fmt.Sprintf(`%d:%d`, u.Soft, u.Hard)
	}
	return out
}
