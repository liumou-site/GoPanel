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
	Name        string       `json:"name"`
	ContainerID int64        `json:"container_id,omitempty"`
	ImageID     string       `json:"image_id"`
	Started     bool         `json:"started"`
	State       string       `json:"state,omitempty"`
	PID         int          `json:"pid,omitempty"`
	IPs         []string     `json:"ips,omitempty"`
	StartError  string       `json:"start_error,omitempty"`
	LogTail     string       `json:"log_tail,omitempty"`
	Steps       []CreateStep `json:"steps"`
	Warnings    []string     `json:"warnings,omitempty"`
}

// CreateContainer 从指定镜像创建 LXC 容器（同步入口，不输出过程日志）。
func CreateContainer(ctx context.Context, opt CreateContainerOptions) (CreateContainerResult, error) {
	return CreateContainerWithLog(ctx, opt, nil)
}

// CreateContainerWithLog 从指定镜像创建 LXC 容器并把步骤进度输出到 logf
// （后台任务使用：任务日志实时显示每一步的开始与结果）。
func CreateContainerWithLog(ctx context.Context, opt CreateContainerOptions, logf func(format string, args ...any)) (CreateContainerResult, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	o := opt.normalized()
	report := PreflightContainer(o)
	if !report.OK {
		return CreateContainerResult{}, fmt.Errorf(`创建前预检未通过: %s`, errorSummary(report))
	}
	applyNetworkPlan(&o, report.Plan)
	result := CreateContainerResult{Name: o.Name, ImageID: o.ImageID, Steps: []CreateStep{}}
	stepNo := 0
	addStep := func(key, label, status, detail string) {
		stepNo++
		result.Steps = append(result.Steps, CreateStep{Key: key, Label: label, Status: status, Detail: detail})
		switch status {
		case StepDone:
			logf(`[步骤 %d] %s 完成：%s`, stepNo, label, detail)
		case StepFailed:
			logf(`[步骤 %d] %s 失败：%s`, stepNo, label, detail)
		case StepSkipped:
			logf(`[步骤 %d] %s 跳过：%s`, stepNo, label, detail)
		}
	}
	logStepStart := func(label string) {
		logf(`[步骤 %d] 开始 %s ...`, stepNo+1, label)
	}
	addStep(StepPreflight, `创建前预检`, StepDone, strings.TrimSpace(planSummary(report)))

	if strings.Compare(o.Network.Mode, NetModeNone) == 0 {
		addStep(StepNetworkSetup, `准备宿主机网络`, StepSkipped, `容器不使用网络`)
	} else if strings.Compare(o.networkLinkType(), LinkTypeMacvlan) == 0 {
		link := plannedBridge(o)
		if !bridgeExists(link) {
			addStep(StepNetworkSetup, `准备宿主机网络`, StepFailed, `物理网卡 `+link+` 不存在`)
			return result, fmt.Errorf(`物理网卡 %s 不存在`, link)
		}
		addStep(StepNetworkSetup, `准备宿主机网络`, StepDone, `macvlan 直连 `+link)
		result.Warnings = append(result.Warnings, `macvlan 容器与宿主机本机地址相互隔离，但可访问局域网与外部网络`)
	} else {
		logStepStart(`准备宿主机网络`)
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

	logStepStart(`准备容器 rootfs`)
	id, image, rootfsDir, mounted, err := prepareRootfsForCreate(ctx, &o, &result, logf)
	if err != nil {
		return result, err
	}

	// 配置改写失败时容器已存在但不完整，必须回滚，避免留下无法启动的半成品。
	result.Warnings = append(result.Warnings, prepareCreateDisks(o.Name, id, o.Disks)...)
	if err := applyCreateConfig(o.Name, o); err != nil {
		cleanupFailedCreate(o.Name, id)
		addStep(StepConfig, `写入容器配置`, StepFailed, err.Error())
		return result, err
	}
	// 记录来源镜像，供列表 / 详情展示；写失败只影响展示，不阻断创建。
	if err := writeImageMeta(o.Name, image); err != nil {
		result.Warnings = append(result.Warnings, `记录镜像元数据失败: `+err.Error())
	}
	addStep(StepConfig, `写入容器配置`, StepDone, configDigest(o))

	// rootfs 仍处于挂载状态时写入容器内 DNS；随后卸载，
	// 启动阶段由 LXC 对镜像文件自行挂载。
	result.Warnings = append(result.Warnings, writeContainerResolvConf(rootfsDir, o)...)
	if mounted {
		if uerr := umountRootfs(ctx, rootfsDir); uerr != nil {
			result.Warnings = append(result.Warnings, uerr.Error())
		}
	}

	netDetail := `无网络`
	if o.Network != nil && strings.Compare(o.Network.Mode, NetModeNone) != 0 {
		netDetail = networkPlanSummary(o.networkLinkType(), o.Network.Bridge) + ` · ` + o.Network.Mode
		netDetail += ` · ` + containerNetworkConfSummary(o.Network)
	}
	result.Warnings = append(result.Warnings, writeContainerNetworkConf(o.Name, o)...)
	addStep(StepNetwork, `配置网络与 DNS`, StepDone, netDetail)

	if !o.Start {
		addStep(StepStart, `启动容器`, StepSkipped, `未勾选“创建后立即启动”`)
		result.State = `stopped`
		return result, nil
	}
	logStepStart(`启动容器`)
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

// prepareRootfsForCreate 分配数字 ID 并准备容器 rootfs：
// 目录模式解包到 rootfs 目录；系统磁盘模式（RootfsSizeGB > 0）创建 ext4
// 稀疏镜像挂载后解包，返回挂载点供后续 DNS 写入，调用方负责卸载。
func prepareRootfsForCreate(ctx context.Context, o *CreateContainerOptions, result *CreateContainerResult, logf func(format string, args ...any)) (id int64, image ImageEntry, rootfsDir string, mounted bool, err error) {
	image, err = FindImage(o.ImageID)
	if err != nil {
		return 0, ImageEntry{}, ``, false, fmt.Errorf(`找不到镜像 %s: %w`, o.ImageID, err)
	}
	// 先分配面板数字 ID：磁盘目录与新 rootfs 都按 ID 落到统一磁盘根目录。
	id, err = containerID(o.Name)
	if err != nil {
		return 0, ImageEntry{}, ``, false, fmt.Errorf(`分配容器 ID 失败: %w`, err)
	}
	o.ContainerID, result.ContainerID = id, id

	target := containerRootfsPath(id)
	if o.RootfsSizeGB > 0 {
		// 系统磁盘：稀疏 ext4 镜像 + loop 挂载，解包与 DNS 写入在挂载点进行。
		img := rootfsImageFile(id)
		logf(`创建 %d GiB 系统磁盘镜像 %s`, o.RootfsSizeGB, img)
		mnt, merr := makeLoopRootfs(ctx, img, o.RootfsSizeGB)
		if merr != nil {
			cleanupFailedCreate(o.Name, id)
			result.Steps = append(result.Steps, CreateStep{Key: StepRootfs, Label: `准备容器 rootfs`, Status: StepFailed, Detail: merr.Error()})
			return 0, image, ``, false, merr
		}
		target, rootfsDir, mounted = mnt, mnt, true
	} else {
		rootfsDir = target
	}

	createCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	var prepErr error
	if strings.Compare(image.Source, `local`) == 0 {
		prepErr = createFromLocal(createCtx, o.Name, image, target)
	} else {
		prepErr = createFromRemote(createCtx, createRemoteParams{Name: o.Name, Image: image, Mirror: o.Mirror, Rootfs: target})
	}
	if prepErr != nil {
		if mounted {
			_ = umountRootfs(ctx, target)
		}
		cleanupFailedCreate(o.Name, id)
		result.Steps = append(result.Steps, CreateStep{Key: StepRootfs, Label: `准备容器 rootfs`, Status: StepFailed, Detail: prepErr.Error()})
		return 0, image, ``, false, prepErr
	}
	detail := imageLabel(image)
	if o.RootfsSizeGB > 0 {
		detail += fmt.Sprintf(` · 系统磁盘 %d GiB（ext4 镜像）`, o.RootfsSizeGB)
	}
	result.Steps = append(result.Steps, CreateStep{Key: StepRootfs, Label: `准备容器 rootfs`, Status: StepDone, Detail: detail})
	return id, image, rootfsDir, mounted, nil
}

// cleanupFailedCreate 回滚创建失败的容器、ID、挂载与磁盘目录。
func cleanupFailedCreate(name string, id int64) {
	// 挂载残留不阻塞回滚：镜像内容已无用，卸载失败由 RemoveAll 兜底。
	_ = umountRootfs(context.Background(), rootfsMountPoint(id))
	_, _ = runLXCTimeout(`destroy`, 60*time.Second, `-n`, name, `-f`)
	diskRootCleanup(id)
	_ = releaseContainerID(name)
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
	parts = append(parts, fmt.Sprintf(`系统磁盘 %d GiB`, o.RootfsSizeGB))
	if o.OnBoot {
		parts = append(parts, fmt.Sprintf(`开机自启（顺序 %d）`, o.StartOrder))
	}
	return strings.Join(parts, ` · `)
}
