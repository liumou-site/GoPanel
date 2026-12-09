// target_endpoint.go 写操作的目标引擎解析。
//
// 容器列表会聚合多个引擎，但“创建容器 / 导入镜像”必须明确落到某一个引擎：
// 同一个镜像只存在于目标引擎的存储里，镜像检查、拉取、创建、启动必须使用
// 同一个客户端。本文件把请求里的可选端点解析成固定目标，供任务上下文持有。
package container

import (
	"fmt"
	"strings"

	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
)

// availableEnginesFn 候选发现入口（单测可替换，避免依赖宿主真实 socket）。
var availableEnginesFn = containersettings.AvailableEngines

// EngineTarget 一次写操作固定的目标引擎。
type EngineTarget struct {
	Endpoint string // 规范化后的引擎端点
	Kind     string // docker / kiri / podman
	Owner    string // 端点所属宿主用户
}

// Label 目标引擎展示名（系统级 Kiri 标注为共享 daemon，避免误解成某个用户）。
func (t EngineTarget) Label() string {
	if strings.EqualFold(t.Kind, `kiri`) && (strings.Compare(t.Owner, ``) == 0 || strings.Compare(t.Owner, `root`) == 0) {
		return `Kiri（系统共享）`
	}
	return containersettings.CandidateLabel(t.Kind, t.Owner)
}

// resolveEngineTarget 解析写操作目标：显式端点必须在本机可用候选内；
// 留空则沿用当前默认引擎。显式端点不允许绕过检测直接连任意 socket。
func resolveEngineTarget(requested string) (EngineTarget, error) {
	clean := strings.TrimSpace(requested)
	if strings.Compare(clean, ``) == 0 {
		endpoint, kind, err := ResolveEndpoint()
		if err != nil {
			return EngineTarget{}, err
		}
		return EngineTarget{
			Endpoint: endpoint, Kind: kind, Owner: containersettings.OwnerOfEndpoint(endpoint),
		}, nil
	}
	normalized, err := containersettings.ValidateRuntimeEndpoint(clean)
	if err != nil {
		return EngineTarget{}, fmt.Errorf(`目标容器引擎地址不合法：%v`, err)
	}
	candidates := availableEnginesFn(containersettings.RuntimeGet().Endpoint)
	for _, candidate := range candidates {
		if strings.Compare(candidate.Endpoint, normalized) != 0 {
			continue
		}
		if strings.Compare(candidate.RestrictedReason, ``) != 0 {
			return EngineTarget{}, fmt.Errorf(`目标容器引擎不可用：%s`, candidate.RestrictedReason)
		}
		if !candidate.Exists || !candidate.Accessible {
			return EngineTarget{}, fmt.Errorf(`目标容器引擎当前不可连接：%s`, normalized)
		}
		return EngineTarget{
			Endpoint: candidate.Endpoint, Kind: candidate.Kind, Owner: candidate.Owner,
		}, nil
	}
	// 给出比“未找到”更具体的原因：端点存在但受限 / 不存在 / 当前用户连不上。
	for _, candidate := range containersettings.DetectEngines() {
		if strings.Compare(candidate.Endpoint, normalized) != 0 {
			continue
		}
		switch {
		case strings.Compare(candidate.RestrictedReason, ``) != 0:
			return EngineTarget{}, fmt.Errorf(`目标容器引擎不可用：%s`, candidate.RestrictedReason)
		case !candidate.Exists:
			return EngineTarget{}, fmt.Errorf(`目标容器引擎不存在：%s`, normalized)
		case !candidate.Accessible:
			return EngineTarget{}, fmt.Errorf(`当前面板用户无法连接目标容器引擎：%s`, normalized)
		}
	}
	return EngineTarget{}, fmt.Errorf(`目标容器引擎不在本机可用引擎列表中：%s，请刷新设置页后重试`, normalized)
}

// client 为固定目标创建独立客户端；调用方负责 Close。
func (t EngineTarget) client() (*client.Client, error) {
	return newClientAt(t.Endpoint)
}

var errAmbiguousContainerRef = &ambiguousContainerRefError{}

type ambiguousContainerRefError struct{}

func (*ambiguousContainerRefError) Error() string {
	return `多个引擎存在同名容器，无法按名称定位；请使用容器 ID 或指定目标引擎`
}
