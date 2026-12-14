// engine_capabilities.go 引擎能力矩阵：静态能力 + 运行时事实。
package container

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/nerdctlapi"

	"github.com/moby/moby/client"
)

// resolveCapabilityTarget 选中能力矩阵的目标引擎：端点优先，其次按类型匹配。
func resolveCapabilityTarget(kind, endpoint string) (EngineTarget, error) {
	if strings.Compare(strings.TrimSpace(endpoint), ``) != 0 {
		return resolveEngineTarget(endpoint)
	}
	cleanKind := strings.ToLower(strings.TrimSpace(kind))
	if strings.Compare(cleanKind, ``) == 0 {
		return resolveEngineTarget(``)
	}
	current, currentKind, err := ResolveEndpoint()
	if err != nil {
		return EngineTarget{}, err
	}
	if strings.EqualFold(currentKind, cleanKind) {
		return resolveEngineTarget(current)
	}
	for _, candidate := range availableEnginesFn(current) {
		if !strings.EqualFold(candidate.Kind, cleanKind) || candidate.RestrictedReason != `` {
			continue
		}
		if !candidate.Exists || !candidate.Accessible {
			continue
		}
		return EngineTarget{Endpoint: candidate.Endpoint, Kind: candidate.Kind, Owner: candidate.Owner}, nil
	}
	return EngineTarget{}, fmt.Errorf(`未找到可用的 %s 引擎`, cleanKind)
}

// EngineCapabilities 读取指定引擎的能力矩阵；endpoint 为空表示当前默认引擎。
// kind 仅在 endpoint 为空时用于选中同类型的首个可用引擎（前端按类型筛选时）。
func (s *Service) EngineCapabilities(kind, endpoint string) (*containerdata.EngineCapabilities, error) {
	target, err := resolveCapabilityTarget(kind, endpoint)
	if err != nil {
		return nil, err
	}
	out := &containerdata.EngineCapabilities{
		Kind: target.Kind, Label: target.Label(), Endpoint: target.Endpoint,
		Owner: target.Owner, Features: engineFeatures(target.Kind),
	}
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		out.Message = err.Error()
		return out, nil
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	ver, verr := cli.ServerVersion(ctx, client.ServerVersionOptions{})
	if verr != nil {
		out.Message = `引擎不可达: ` + verr.Error()
		return out, nil
	}
	out.Reachable = true
	out.Version = ver.Version
	out.APIVersion = ver.APIVersion
	info, ierr := cli.Info(ctx, client.InfoOptions{})
	if ierr != nil {
		out.Warnings = append(out.Warnings, `读取引擎详细信息失败: `+ierr.Error())
	} else {
		out.StorageDriver = info.Info.Driver
		out.CgroupVersion = info.Info.CgroupVersion
		out.SecurityOptions = info.Info.SecurityOptions
		out.Rootless = isRootlessInfo(info.Info.SecurityOptions)
	}
	// 扫描器是面板外部依赖：装了才开放扫描入口，避免按钮存在但必然失败。
	if feature, ok := out.Features[containerdata.CapImageScan]; ok && feature.Enabled {
		if path, lookErr := exec.LookPath(`trivy`); lookErr != nil || strings.Compare(path, ``) == 0 {
			out.Features[containerdata.CapImageScan] = unavailable(`未安装 trivy 镜像扫描器`)
		}
	}
	// nerdctl build 依赖 buildkitd/buildctl；探测失败时动态降级，原因直接展示给用户。
	if strings.EqualFold(target.Kind, settingsdata.KindNerdctl) {
		if feature, ok := out.Features[containerdata.CapImageBuild]; ok && feature.Enabled {
			if probeErr := nerdctlapi.BuildAvailable(); probeErr != nil {
				out.Features[containerdata.CapImageBuild] = unavailable(`镜像构建不可用: ` + probeErr.Error())
			}
		}
	}
	return out, nil
}

// engineFeatures 构建静态能力矩阵（不依赖引擎在线状态）。
func engineFeatures(kind string) map[string]containerdata.EngineFeature {
	features := map[string]containerdata.EngineFeature{}
	// Docker API 兼容引擎的公共能力。
	dockerCompatible := IsDockerCompatibleKind(kind)
	if dockerCompatible {
		for _, key := range []string{
			containerdata.CapContainerUpdate, containerdata.CapContainerPause,
			containerdata.CapContainerKill, containerdata.CapContainerHealth,
			containerdata.CapContainerEvents, containerdata.CapContainerFiles,
			containerdata.CapImageBuild, containerdata.CapImageImportExport,
			containerdata.CapImageSync, containerdata.CapCompose,
			containerdata.CapNetworkCRUD, containerdata.CapVolumeCRUD,
		} {
			features[key] = available()
		}
	}
	if strings.EqualFold(kind, settingsdata.KindLXC) {
		for _, key := range []string{
			containerdata.CapContainerPause, containerdata.CapContainerKill,
			containerdata.CapContainerSnapshot, containerdata.CapContainerDisk,
			containerdata.CapContainerStartup, containerdata.CapContainerBind,
			containerdata.CapContainerArchive,
		} {
			features[key] = available()
		}
		for _, key := range []string{
			containerdata.CapContainerUpdate, containerdata.CapContainerHealth,
			containerdata.CapContainerEvents, containerdata.CapContainerFiles,
			containerdata.CapImageBuild, containerdata.CapImageImportExport,
			containerdata.CapImageSync, containerdata.CapCompose,
			containerdata.CapNetworkCRUD, containerdata.CapVolumeCRUD,
			containerdata.CapDaemonConfig, containerdata.CapDaemonRestart,
			containerdata.CapMirrorConfig,
		} {
			features[key] = unavailable(`LXC 系统容器没有 Docker 对应语义`)
		}
		return features
	}
	if !dockerCompatible {
		return features
	}
	// Docker 专属守护进程能力。
	if strings.EqualFold(kind, settingsdata.KindDocker) {
		features[containerdata.CapDaemonConfig] = available()
		features[containerdata.CapDaemonRestart] = available()
		features[containerdata.CapMirrorConfig] = available()
	} else {
		features[containerdata.CapDaemonConfig] = unavailable(`仅 Docker 守护进程支持 daemon.json 配置`)
		features[containerdata.CapDaemonRestart] = unavailable(`仅 Docker 守护进程支持安全重启`)
		features[containerdata.CapMirrorConfig] = unavailable(`仅 Docker 守护进程支持镜像加速配置`)
	}
	// LXC 有独立的资源/磁盘/绑定入口；Docker 兼容引擎的归档能力由 API 提供。
	features[containerdata.CapContainerSnapshot] = unavailable(`Docker 容器请使用提交镜像或导出容器配置`)
	features[containerdata.CapContainerDisk] = unavailable(`仅 LXC 支持面板附加磁盘`)
	features[containerdata.CapContainerStartup] = unavailable(`仅 LXC 支持开机自启与启动顺序`)
	features[containerdata.CapContainerBind] = unavailable(`仅 LXC 支持宿主机目录绑定`)
	features[containerdata.CapContainerArchive] = unavailable(`仅 LXC 支持模板/克隆/镜像导出`)
	features[containerdata.CapImageScan] = available()
	return features
}

func available() containerdata.EngineFeature {
	return containerdata.EngineFeature{Enabled: true}
}

func unavailable(reason string) containerdata.EngineFeature {
	return containerdata.EngineFeature{Enabled: false, Reason: reason}
}

func isRootlessInfo(options []string) bool {
	for _, item := range options {
		text := strings.ToLower(item)
		if strings.Contains(text, `rootless`) {
			return true
		}
	}
	return false
}

// EngineCapabilitySupported 供后端其他域做最终拦截，避免前端绕过。
// 未知能力键按不支持处理。
func (s *Service) EngineCapabilitySupported(endpoint, key string) (bool, string, error) {
	caps, err := s.EngineCapabilities(``, endpoint)
	if err != nil {
		return false, ``, err
	}
	item, ok := caps.Features[key]
	if !ok || !item.Enabled {
		reason := item.Reason
		if strings.Compare(reason, ``) == 0 {
			reason = fmt.Sprintf(`当前引擎不支持 %s`, key)
		}
		return false, reason, nil
	}
	return true, ``, nil
}
