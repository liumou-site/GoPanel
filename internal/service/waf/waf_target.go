// waf_target.go WAF 生效目标的运行形态探测（native / docker）与容器操作。
//
// 面板的 Web 服务有两种形态：宿主机原生安装（systemd / 裸二进制）与
// 容器运行（商店安装或自建 nginx/openresty 容器）。WAF 的规则文件路径、
// 配置检查与重载都按「当前生效目标」的形态分派：
//   - native：沿用宿主机路径与 systemctl / 本机二进制（waf_render.go）；
//   - docker：规则文件按容器挂载映射为容器内逻辑路径（商店 nginx 应用
//     约定把面板 data/waf 挂载进容器），检查与重载走 docker exec。
//
// 说明：不直接依赖 sysconfig/webserver（webserver → configsync → waf
// 会成环），容器探测复用 servicemgr 的容器感知口径，路径映射复用
// model 层的 HostToLogical——与 webserver 的探测同源同口径。
package waf

import (
	"path/filepath"
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// wafServerKinds WAF 生效目标的候选服务（nginx 系；顺序即优先级）。
var wafServerKinds = []string{`nginx`, `openresty`}

// wafMountPoint 容器模式下规则文件的约定挂载点（商店 nginx 应用模板
// 声明把面板 data/waf 挂载到这里；见 docs/store/spec.md 的 WAF 章节）。
const wafMountPoint = `/waf`

// engineTarget WAF 当前生效目标的运行形态上下文。
type engineTarget struct {
	// runMode native / docker（servicemgrdata.Mode*）
	runMode string
	// kind nginx / openresty
	kind string
	// container 容器名（docker 形态；native 为空）
	container string
	// mounts 容器挂载清单（docker 形态；native 为空）
	mounts []servicemgrdata.MountInfo
}

// logicalDataDir 目标视角下 data/waf 的引用路径：
//   - native：宿主机绝对路径（nginx 配置内引用本机路径）；
//   - docker：按容器挂载映射的容器内逻辑路径（约定挂载点 /waf；
//     未按约定挂载时回退约定值——渲染出路径但容器内不存在，
//     Apply/Detect 阶段的提示会说明原因）。
func (t *engineTarget) logicalDataDir() string {
	if t == nil || strings.Compare(t.runMode, servicemgrdata.ModeDocker) != 0 {
		return filepath.ToSlash(filepath.Clean(dataDir()))
	}
	abs := absDataDir()
	if logical := servicemgrdata.HostToLogical(t.mounts, abs); strings.Compare(logical, ``) != 0 {
		return logical
	}
	return wafMountPoint
}

// mounted 规则文件目录是否已挂载进容器（docker 形态专用判断）。
func (t *engineTarget) mounted() bool {
	if t == nil || strings.Compare(t.runMode, servicemgrdata.ModeDocker) != 0 {
		return true
	}
	return strings.Compare(servicemgrdata.HostToLogical(t.mounts, absDataDir()), ``) != 0
}

// absDataDir data/waf 的宿主机绝对路径（挂载映射与日志展示用）。
func absDataDir() string {
	abs, err := filepath.Abs(dataDir())
	if err != nil {
		return dataDir()
	}
	return abs
}

// resolveEngineTarget 探测当前生效目标：原生优先（与既有行为一致），
// 无原生 nginx 时枚举容器形态（nginx / openresty，取运行中的默认容器）。
// 都不存在时返回 nil（调用方按「未检测到 Web 服务」处理）。
func resolveEngineTarget() *engineTarget {
	// 1) 原生形态：本机存在 nginx / openresty 二进制即生效
	if bin := nginxBinary(); strings.Compare(bin, ``) != 0 {
		kind := `nginx`
		if strings.Contains(bin, `openresty`) {
			kind = `openresty`
		}
		return &engineTarget{runMode: servicemgrdata.ModeNative, kind: kind}
	}
	// 2) 容器形态：按候选服务逐个取默认容器（host 网络 > 运行中 > 首个）
	for _, kind := range wafServerKinds {
		st := servicemgr.Svc.StatusWithSelection(kind, ``)
		if st == nil || strings.Compare(st.RunMode, servicemgrdata.ModeDocker) != 0 || !st.Installed || !st.Running {
			continue
		}
		if st.Container == nil || strings.Compare(st.Container.Name, ``) == 0 {
			continue
		}
		return &engineTarget{
			runMode:   servicemgrdata.ModeDocker,
			kind:      kind,
			container: st.Container.Name,
			mounts:    st.Container.Mounts,
		}
	}
	return nil
}

// detectContainerCoraza 探测目标容器是否已加载 coraza 模块：
// 在容器内 grep 主配置候选（任一含 coraza 即已注入 load_module）。
// 容器未运行 / exec 失败一律视为未安装（与原生口径一致，不猜）。
func detectContainerCoraza(container string) bool {
	grep := `grep -qs coraza ` + strings.Join(containerConfCandidates(), ` `)
	_, code, err := servicemgr.Svc.ContainerExec(container, []string{`sh`, `-c`, grep})
	return err == nil && code == 0
}

// containerConfCandidates 容器内主配置候选路径（与 nginxConfCandidates 同集）。
func containerConfCandidates() []string {
	return nginxConfCandidates()
}

// containerCheck 容器内配置语法检查（openresty 命令缺失时回退 nginx，
// 与 webserver 的容器检查同口径）。
func containerCheck(container, kind string) error {
	primary, fallback := `nginx`, ``
	if strings.Compare(kind, `openresty`) == 0 {
		primary, fallback = `openresty`, `nginx`
	}
	out, code, err := servicemgr.Svc.ContainerExec(container, []string{primary, `-t`})
	if strings.Compare(fallback, ``) != 0 && (code == 127 || (err != nil && code == -1)) {
		out, code, err = servicemgr.Svc.ContainerExec(container, []string{fallback, `-t`})
	}
	if err != nil {
		return errInvalid(`容器内配置检查执行失败: ` + err.Error())
	}
	if code != 0 {
		return errInvalid(`容器内配置检查未通过: ` + strings.TrimSpace(out))
	}
	return nil
}

// containerReload 容器内重载（nginx -s reload / openresty -s reload）。
func containerReload(container, kind string) error {
	primary, fallback := `nginx`, ``
	if strings.Compare(kind, `openresty`) == 0 {
		primary, fallback = `openresty`, `nginx`
	}
	out, code, err := servicemgr.Svc.ContainerExec(container, []string{primary, `-s`, `reload`})
	if strings.Compare(fallback, ``) != 0 && (code == 127 || (err != nil && code == -1)) {
		out, code, err = servicemgr.Svc.ContainerExec(container, []string{fallback, `-s`, `reload`})
	}
	if err != nil {
		return errInvalid(`容器内重载失败: ` + err.Error())
	}
	if code != 0 {
		return errInvalid(`容器内重载失败（退出码 ` + strconv.Itoa(code) + `）: ` + strings.TrimSpace(out))
	}
	return nil
}

// containerMountHint 容器未挂载规则目录时的说明文案（Apply 提示 / Reload 报错共用）。
func containerMountHint(t *engineTarget) string {
	return `容器 ` + t.container + ` 未挂载面板规则目录（宿主机 ` + absDataDir() +
		` → 容器内 ` + wafMountPoint + `），WAF 规则无法生效。` +
		`请在商店 nginx 应用描述中声明该挂载卷（见 docs/store/spec.md 的 WAF 章节），重建容器后重试`
}
