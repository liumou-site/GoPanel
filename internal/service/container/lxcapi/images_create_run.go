package lxcapi

// images_create_run.go 记录一次 LXC 创建的过程上下文。
//
// 创建流程的每一步（宿主机网络、配置落盘、DNS/网络、启动）都需要同时改结果、
// 写任务日志并维护步骤序号。把这些收进 createRun 的方法，既让
// CreateContainerWithLog 保持线性可读，也避免单函数语句数越过门禁上限。

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// createRun 一次创建的进度上下文：选项、累计结果与步骤日志。
// 步骤拆成方法是为了让 CreateContainerWithLog 保持可读（单函数语句数受门禁约束）。
type createRun struct {
	o      CreateContainerOptions
	result CreateContainerResult
	logf   func(format string, args ...any)
	stepNo int
}

// addStep 追加一步执行结果并按状态输出任务日志。
func (r *createRun) addStep(key, label, status, detail string) {
	r.stepNo++
	r.result.Steps = append(r.result.Steps, CreateStep{Key: key, Label: label, Status: status, Detail: detail})
	switch status {
	case StepDone:
		r.logf(`[步骤 %d] %s 完成：%s`, r.stepNo, label, detail)
	case StepFailed:
		r.logf(`[步骤 %d] %s 失败：%s`, r.stepNo, label, detail)
	case StepSkipped:
		r.logf(`[步骤 %d] %s 跳过：%s`, r.stepNo, label, detail)
	}
}

// logStart 输出下一步的开始提示（成功/失败由随后的 addStep 补齐）。
func (r *createRun) logStart(label string) {
	r.logf(`[步骤 %d] 开始 %s ...`, r.stepNo+1, label)
}

// setupNetwork 只做宿主机侧网络准备：macvlan 校验物理网卡存在，
// 其余模式确保 LXC 桥与 NAT/转发规则就绪。
func (r *createRun) setupNetwork() error {
	o := r.o
	if strings.Compare(o.Network.Mode, NetModeNone) == 0 {
		r.addStep(StepNetworkSetup, `准备宿主机网络`, StepSkipped, `容器不使用网络`)
		return nil
	}
	if strings.Compare(o.networkLinkType(), LinkTypeMacvlan) == 0 {
		link := plannedBridge(o)
		if !bridgeExists(link) {
			r.addStep(StepNetworkSetup, `准备宿主机网络`, StepFailed, `物理网卡 `+link+` 不存在`)
			return fmt.Errorf(`物理网卡 %s 不存在`, link)
		}
		r.addStep(StepNetworkSetup, `准备宿主机网络`, StepDone, `macvlan 直连 `+link)
		r.result.Warnings = append(r.result.Warnings, `macvlan 容器与宿主机本机地址相互隔离，但可访问局域网与外部网络`)
		return nil
	}
	r.logStart(`准备宿主机网络`)
	status, err := EnsureLXCNetwork(NetworkCreateOptions{Bridge: plannedBridge(o)})
	if err != nil {
		r.addStep(StepNetworkSetup, `准备宿主机网络`, StepFailed, err.Error())
		return err
	}
	if !status.NAT || !status.Forward {
		r.result.Warnings = append(r.result.Warnings, `宿主机网络规则仍不完整，容器可能无法正常联网`)
	}
	r.addStep(StepNetworkSetup, `准备宿主机网络`, StepDone, `桥 `+status.Bridge)
	return nil
}

// writeConfig 写容器配置与来源镜像元数据；配置写失败必须回滚已建容器。
func (r *createRun) writeConfig(id int64, image ImageEntry) error {
	o := r.o
	if err := applyCreateConfig(o.Name, o); err != nil {
		cleanupFailedCreate(o.Name, containerDiskRootAt(o.DiskDir, id))
		r.addStep(StepConfig, `写入容器配置`, StepFailed, err.Error())
		return err
	}
	// 记录来源镜像，供列表 / 详情展示；写失败只影响展示，不阻断创建。
	if err := writeImageMeta(o.Name, image); err != nil {
		r.result.Warnings = append(r.result.Warnings, `记录镜像元数据失败: `+err.Error())
	}
	r.addStep(StepConfig, `写入容器配置`, StepDone, configDigest(o))
	return nil
}

// writeRuntimeNetwork 在 rootfs 仍挂载时写入容器内 DNS，随后卸载；
// 启动阶段由 LXC 对镜像文件自行挂载。网络配置同样在此落盘。
func (r *createRun) writeRuntimeNetwork(ctx context.Context, rootfsDir string, mounted bool) {
	o := r.o
	r.result.Warnings = append(r.result.Warnings, writeContainerResolvConf(rootfsDir, o)...)
	if mounted {
		if uerr := umountRootfs(ctx, rootfsDir); uerr != nil {
			r.result.Warnings = append(r.result.Warnings, uerr.Error())
		}
	}
	netDetail := `无网络`
	if o.Network != nil && strings.Compare(o.Network.Mode, NetModeNone) != 0 {
		netDetail = networkPlanSummary(o.networkLinkType(), o.Network.Bridge) + ` · ` + o.Network.Mode
		netDetail += ` · ` + containerNetworkConfSummary(o.Network)
	}
	r.result.Warnings = append(r.result.Warnings, writeContainerNetworkConf(o.Name, o)...)
	r.addStep(StepNetwork, `配置网络与 DNS`, StepDone, netDetail)
}

// start 启动容器并回填状态；启动失败保留容器，附带启动日志尾部便于排查。
func (r *createRun) start(ctx context.Context) {
	r.logStart(`启动容器`)
	startCtx, startCancel := context.WithTimeout(ctx, startWaitBudget+ipWaitBudget+30*time.Second)
	defer startCancel()
	start := startAndVerify(startCtx, r.o.Name)
	r.result.Started = start.Started
	r.result.State = start.State
	r.result.PID = start.PID
	r.result.IPs = start.IPs
	if !start.Started {
		r.result.StartError = start.Error
		r.result.LogTail = start.LogTail
		r.addStep(StepStart, `启动容器`, StepFailed, start.Error)
		return
	}
	detail := fmt.Sprintf(`RUNNING · pid %d · 耗时 %d ms`, start.PID, start.Duration)
	if len(start.IPs) > 0 {
		detail += ` · ` + strings.Join(start.IPs, `, `)
	}
	r.addStep(StepStart, `启动容器`, StepDone, detail)
}
