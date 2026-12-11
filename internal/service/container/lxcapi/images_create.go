package lxcapi

// images_create.go 从远程缓存镜像或本地镜像创建 LXC 容器。
//
// 创建流程参考 PVE：预检 → 准备 rootfs → 写配置（资源/主机名/网络/自启）
// → 写 DNS → 启动并确认 RUNNING。每一步都回传状态，创建阶段失败会回滚
// 销毁容器；启动阶段失败保留容器，附启动日志便于排查。

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// 创建步骤标识。
const (
	StepPreflight    = `preflight`
	StepNetworkSetup = `network_setup`
	StepRootfs       = `rootfs`
	StepConfig       = `config`
	StepNetwork      = `network`
	StepStart        = `start`
)

// 创建步骤状态。
const (
	StepDone    = `done`
	StepFailed  = `failed`
	StepSkipped = `skipped`
)

// CreateStep 单个创建步骤的执行结果。
type CreateStep struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// CreateContainerResult 创建结果；启动失败时容器仍保留，便于用户排查。
type CreateContainerResult struct {
	Name       string       `json:"name"`
	ImageID    string       `json:"image_id"`
	Started    bool         `json:"started"`
	State      string       `json:"state,omitempty"`
	PID        int          `json:"pid,omitempty"`
	IPs        []string     `json:"ips,omitempty"`
	StartError string       `json:"start_error,omitempty"`
	LogTail    string       `json:"log_tail,omitempty"`
	Steps      []CreateStep `json:"steps"`
	Warnings   []string     `json:"warnings,omitempty"`
}

// CreateContainer 从指定镜像创建 LXC 容器。
func CreateContainer(ctx context.Context, opt CreateContainerOptions) (CreateContainerResult, error) {
	o := opt.normalized()
	report := PreflightContainer(o)
	if !report.OK {
		return CreateContainerResult{}, fmt.Errorf(`创建前预检未通过: %s`, errorSummary(report))
	}
	result := CreateContainerResult{Name: o.Name, ImageID: o.ImageID, Steps: []CreateStep{}}
	addStep := func(key, label, status, detail string) {
		result.Steps = append(result.Steps, CreateStep{Key: key, Label: label, Status: status, Detail: detail})
	}
	addStep(StepPreflight, `创建前预检`, StepDone, strings.TrimSpace(planSummary(report)))

	if strings.Compare(o.Network.Mode, NetModeNone) == 0 {
		addStep(StepNetworkSetup, `准备宿主机网络`, StepSkipped, `容器不使用网络`)
	} else {
		status, err := EnsureLXCNetwork(NetworkCreateOptions{Bridge: plannedBridge(o)})
		if err != nil {
			addStep(StepNetworkSetup, `准备宿主机网络`, StepFailed, err.Error())
			return result, err
		}
		detail := `桥 ` + status.Bridge
		if !status.NAT || !status.Forward {
			result.Warnings = append(result.Warnings, `宿主机网络规则仍不完整，容器可能无法正常联网`)
		}
		addStep(StepNetworkSetup, `准备宿主机网络`, StepDone, detail)
	}

	image, err := FindImage(o.ImageID)
	if err != nil {
		return result, fmt.Errorf(`找不到镜像 %s: %w`, o.ImageID, err)
	}
	createCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	var prepErr error
	if strings.Compare(image.Source, `local`) == 0 {
		prepErr = createFromLocal(createCtx, o.Name, image)
	} else {
		prepErr = createFromRemote(createCtx, o.Name, image, o.Mirror)
	}
	if prepErr != nil {
		_, _ = runLXCTimeout(`destroy`, 60*time.Second, `-n`, o.Name, `-f`)
		addStep(StepRootfs, `准备容器 rootfs`, StepFailed, prepErr.Error())
		return result, prepErr
	}
	addStep(StepRootfs, `准备容器 rootfs`, StepDone, imageLabel(image))

	// 配置改写失败时容器已存在但不完整，必须回滚，避免留下无法启动的半成品。
	if err := applyCreateConfig(o.Name, o); err != nil {
		_, _ = runLXCTimeout(`destroy`, 60*time.Second, `-n`, o.Name, `-f`)
		addStep(StepConfig, `写入容器配置`, StepFailed, err.Error())
		return result, err
	}
	// 记录来源镜像，供列表 / 详情展示；写失败只影响展示，不阻断创建。
	if err := writeImageMeta(o.Name, image); err != nil {
		result.Warnings = append(result.Warnings, `记录镜像元数据失败: `+err.Error())
	}
	addStep(StepConfig, `写入容器配置`, StepDone, configDigest(o))

	netDetail := `无网络`
	if o.Network != nil && strings.Compare(o.Network.Mode, NetModeNone) != 0 {
		netDetail = bridgeOrNone(o.Network.Bridge) + ` · ` + o.Network.Mode
	}
	result.Warnings = append(result.Warnings, writeContainerResolvConf(o.Name, o)...)
	addStep(StepNetwork, `配置网络与 DNS`, StepDone, netDetail)

	if !o.Start {
		addStep(StepStart, `启动容器`, StepSkipped, `未勾选“创建后立即启动”`)
		result.State = `stopped`
		return result, nil
	}
	startCtx, startCancel := context.WithTimeout(ctx, startWaitBudget+ipWaitBudget+30*time.Second)
	defer startCancel()
	start := startAndVerify(startCtx, o.Name)
	result.Started = start.Started
	result.State = start.State
	result.PID = start.PID
	result.IPs = start.IPs
	if !start.Started {
		result.StartError = start.Error
		result.LogTail = start.LogTail
		addStep(StepStart, `启动容器`, StepFailed, start.Error)
		return result, nil
	}
	detail := fmt.Sprintf(`RUNNING · pid %d · 耗时 %d ms`, start.PID, start.Duration)
	if len(start.IPs) > 0 {
		detail += ` · ` + strings.Join(start.IPs, `, `)
	}
	addStep(StepStart, `启动容器`, StepDone, detail)
	return result, nil
}

// errorSummary 把预检中的 error 条目拼成一句话。
func errorSummary(r PreflightResult) string {
	parts := []string{}
	for _, item := range r.Items {
		if strings.Compare(item.Level, checkError) == 0 {
			parts = append(parts, item.Message)
		}
	}
	if len(parts) == 0 {
		return `未知原因`
	}
	return strings.Join(parts, `；`)
}

// planSummary 预检通过后的计划摘要。
func planSummary(r PreflightResult) string {
	return fmt.Sprintf(`%d 核 / %d MB 内存 / %d MB swap`, r.Plan.Cores, r.Plan.MemoryMB, r.Plan.SwapMB)
}

func imageLabel(image ImageEntry) string {
	if strings.Compare(image.Source, `local`) == 0 {
		if strings.Compare(image.File, ``) != 0 {
			return image.File
		}
		return image.ID
	}
	return image.ID + `（download 缓存）`
}

// configDigest 配置摘要，方便用户核对写入结果。
func configDigest(o CreateContainerOptions) string {
	parts := []string{`主机名 ` + o.Hostname}
	if set := o.cpusetExpr(); strings.Compare(set, ``) != 0 {
		parts = append(parts, `cpuset `+set)
	}
	if v := o.memoryBytes(); v > 0 {
		parts = append(parts, fmt.Sprintf(`内存 %d MB`, v/1024/1024))
	}
	if o.OnBoot {
		parts = append(parts, `开机自启`)
	}
	return strings.Join(parts, ` · `)
}
