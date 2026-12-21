// store_task.go 商店应用安装的后台任务化。
//
// execute=true 的安装改为创建任务中心任务并立即返回任务 ID：渲染计划、
// 落盘、预拉取镜像、关联数据库、启动容器、登记记录各步骤由后台 goroutine
// 顺序执行（步骤实现见 store_task_steps.go，二进制链路见 store_binary_task.go），
// 前端只是弹出后台的实时进度（轮询任务详情），HTTP 请求不再阻塞等待安装，
// 也就没有「镜像太大导致前端超时」这一说。
//
// 任务开放强制终止（ForceStop=true）：安装类属于无害任务，中途终止只会
// 留下可重装的半成品（镜像已拉到本地，重装反而更快），用户不必干等。
// execute=false（仅生成计划）保持同步路径不变。
package service

import (
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// storeTaskContext 单次安装任务的步骤间共享数据（闭包持有，串行执行无竞态）
type storeTaskContext struct {
	app     *storedata.App
	req     *StoreApplyRequest
	spec    *StoreAppSpec
	plan    *StoreInstallPlan
	dbRes   []*storeDatabaseResolve
	dbLinks []*storedata.InstalledDBLink // 创建成功的关联清单（落库到安装记录）
	// mountLogs 挂载目录准备阶段的输出
	mountLogs string
	// syncLogs 配置初始化阶段的输出
	syncLogs string
}

// ApplyStoreTask 创建安装任务并立即返回任务 ID（后台 goroutine 执行安装）。
// 同一应用存在运行中的安装任务时返回 ErrTaskRunning（防重入）。
// 步骤列表按应用类型组装：docker 走 compose 链路（镜像预拉取 / 挂载 / 数据库 /
// 容器启动），binary 走下载解压 + systemd 链路（见 store_binary_task.go）。
func (s *StoreService) ApplyStoreTask(app *storedata.App, req *StoreApplyRequest) (string, error) {
	// 步骤间共享数据由闭包持有，任务内串行执行无竞态
	tc := &storeTaskContext{app: app, req: req}
	var steps []tasksvc.Step
	spec, perr := ParseStoreApp([]byte(app.Spec))
	if perr != nil {
		return ``, fmt.Errorf(`解析应用描述失败: %w`, perr)
	}
	// 部署类型：多类型应用由请求指定（Type 为空取主类型），归一化后写入请求
	typ, terr := resolveStoreInstallType(spec, req.Type)
	if terr != nil {
		return ``, terr
	}
	tc.req.Type = typ
	tc.spec = spec
	// 安装任务启动前再校验一次引擎：预览与点击安装之间用户可能切换了引擎。
	if strings.Compare(typ, StoreTypeDocker) == 0 {
		if err := checkStoreDockerEngine(); err != nil {
			return ``, err
		}
	}
	// 离线标记由仓库键推导（离线导入的应用固定 __offline__ 仓库键）：
	// 安装任务的镜像 / 归档数据来源据此切换为上传的离线包（不联网）。
	tc.req.Offline = StoreIsOfflineApp(app) || req.Offline
	// 点击“开始安装”时先同步做一次端口预检：有冲突直接返回 400，不创建任务、
	// 不写“安装中”占位记录，前端因此停在第二步展示冲突，而不是进入第三步才失败。
	// 任务内的端口检查仍保留，作为安装过程中端口被抢占的最后防线。
	if !req.Upgrade {
		vars := buildInstallVars(spec, req, nil, storePendingVersion(app, req))
		conflicts := storePortConflicts(app.Ident, resolveStorePortChecks(spec, req, vars))
		if len(conflicts) > 0 {
			return ``, fmt.Errorf(`端口占用冲突：%s；请返回安装向导修改宿主机端口，或先停止占用该端口的服务`,
				strings.Join(conflicts, `；`))
		}
	}
	switch typ {
	case StoreTypeBinary:
		steps = s.binaryTaskSteps(tc)
	case StoreTypePackage:
		steps = s.packageTaskSteps(tc)
	default:
		steps = s.dockerTaskSteps(tc)
	}
	// 安装记录先落「安装中」：应用列表在安装期间就能看到这条记录。
	// 放在创建任务之前，是为了避免「任务跑完才写 installing」把终态又冲掉；
	// 任务创建失败（同应用已有运行中任务）时把这条占位记录修正掉。
	s.markInstallPending(app, req)
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateInstall,
		Name:         fmt.Sprintf(`安装 [%s]`, app.Ident),
		ResourceUuid: app.Ident,
		ForceStop:    true, // 安装属无害任务：允许在任务中心强制终止
		// 任务失败 / 被终止时修正安装记录状态（成功由登记步骤覆盖）
		OnFinish: s.markInstallInterruptedByTask,
	}, steps...)
	if err != nil {
		s.markInstallInterrupted(app.Ident)
		return ``, err
	}
	return id, nil
}

// dockerTaskSteps docker 类型应用的安装步骤（compose 链路）。
// 一键更新只保留「主程序相关」步骤：数据库关联 / 配置初始化 / 上游节点是
// 一次性资源，重复执行会重置账密或覆盖用户配置。
func (s *StoreService) dockerTaskSteps(tc *storeTaskContext) []tasksvc.Step {
	// 镜像步骤按数据来源区分：在线「预拉取镜像」（docker pull），
	// 离线「加载本地镜像」（docker load 上传的归档）。
	imageStep := tasksvc.Step{Name: `预拉取镜像`, Fn: s.taskStepPullImages(tc)}
	if tc.req.Offline {
		imageStep = tasksvc.Step{Name: `加载离线镜像`, Fn: s.taskStepLoadOfflineImages(tc)}
	}
	if tc.req.Upgrade {
		return []tasksvc.Step{
			{Name: `校验并渲染更新计划`, Fn: s.taskStepPlan(tc)},
			// 镜像必须先拉取成功再落盘/动网络/重建容器：失败时现有应用完全不受影响
			imageStep,
			{Name: `落盘编排与环境变量文件`, Fn: s.taskStepWriteFiles(tc)},
			{Name: `准备容器网络`, Fn: s.taskStepPrepareNetworks(tc)},
			{Name: `重建容器`, Fn: s.taskStepDockerUpgradeStart(tc)},
			{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
		}
	}
	return []tasksvc.Step{
		{Name: `校验并渲染安装计划`, Fn: s.taskStepPlan(tc)},
		{Name: `检查端口占用`, Fn: s.taskStepPortCheck(tc)},
		{Name: `落盘编排与环境变量文件`, Fn: s.taskStepWriteFiles(tc)},
		{Name: `准备容器网络`, Fn: s.taskStepPrepareNetworks(tc)},
		imageStep,
		{Name: `准备挂载目录`, Fn: s.taskStepMounts(tc)},
		{Name: `开放防火墙端口`, Fn: s.taskStepFirewall(tc)},
		{Name: `关联数据库`, Fn: s.taskStepDatabase(tc)},
		{Name: `初始化配置文件`, Fn: s.taskStepInitFiles(tc)},
		{Name: `启动容器`, Fn: s.taskStepStart(tc)},
		{Name: `创建后端节点与上游`, Fn: s.taskStepUpstream(tc)},
		{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
	}
}
