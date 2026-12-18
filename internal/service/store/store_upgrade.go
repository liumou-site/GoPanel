// store_upgrade.go 已安装应用的「一键更新」入口。
//
// 与重新安装的区别：安装时确定的自定义参数全部沿用，只把主程序换到平台最新版本 ——
//   - 选项值从安装记录的 variables 恢复（AI 密钥 / 数据库账密等派生变量不回填，
//     由各自的绑定逻辑重新注入）；
//   - docker：沿用现有 compose.yaml 作为编排（用户改过的挂载 / 端口不会被模板
//     重新渲染覆盖），只更新 .env 里的版本变量后重建容器；
//   - binary：归档解压到临时目录，仅替换可执行文件，配置与 .env 原地保留；
//     原本在运行的服务重启，原本停止的保持停止；
//   - 数据库关联 / 配置初始化 / 上游节点属于一次性资源，更新时不重复创建。
//
// 版本口径：Docker 更新不再解析平台 tag，沿用安装记录里的镜像引用，只重新
// 拉取该引用（是否更新由镜像摘要检测）；二进制更新仍取平台最新 tag，
// 平台不可用时回退应用注册版本。
package service

import (
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

// StoreUpgradeResult 一键更新受理结果：后台任务创建即返回，进度在任务中心查看。
type StoreUpgradeResult struct {
	TaskID string `json:"task_id"`
}

// UpgradeStore 创建一键更新任务并返回任务 ID。
// 参数沿用安装记录，用户无需重新填写任何表单；version 非空时按预览到的
// 目标 tag 执行（走既有 resolveExplicitStoreVersion 校验），避免预览与
// 实际更新二次解析出不同版本。
func (s *StoreService) UpgradeStore(id uint, operator, version string) (string, error) {
	return s.upgradeStore(id, operator, version, storedata.UpdateTriggerManual)
}

// UpgradeStoreFromRunner runner-go 部署任务触发的应用更新（记录中标记 runner_deploy 来源）。
func (s *StoreService) UpgradeStoreFromRunner(id uint, version string) (string, error) {
	return s.upgradeStore(id, `runner-go`, version, storedata.UpdateTriggerRunnerDeploy)
}

func (s *StoreService) upgradeStore(id uint, operator, version, trigger string) (taskID string, err error) {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	typ := strings.TrimSpace(installed.Type)
	fromVersion := strings.TrimSpace(installed.Version)
	toVersion := strings.TrimSpace(version)
	defer func() {
		if err != nil {
			recordStoreUpdateFailure(&storedata.StoreUpdateFailureParams{
				Installed: installed, Type: typ, FromVersion: fromVersion, ToVersion: toVersion,
				Trigger: trigger, Operator: operator, Message: err.Error(),
			})
		}
	}()
	if strings.Compare(installed.Status, taskdata.InstallTaskRunning) == 0 {
		return ``, fmt.Errorf(`该应用已有安装 / 更新任务在执行，请等待完成后再更新`)
	}
	app, err := s.storeUpgradeApp(installed)
	if err != nil {
		return ``, err
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return ``, fmt.Errorf(`应用描述解析失败: %w`, err)
	}
	// 版本口径严格区分：容器应用用镜像 tag / 摘要，源码 tag 只给二进制用
	typ = storeVersionSourceType(app, spec, installed)
	targetVersion := strings.TrimSpace(version)
	if strings.Compare(typ, StoreTypeDocker) == 0 {
		// Docker 的两类更新：
		//  1. 镜像摘要变化（滚动标签 dev/latest）→ 沿用安装记录版本，只重拉镜像；
		//  2. 平台发布了新的镜像 tag（版本写死在 tag 里的应用，如 share-go）
		//     → 必须用预览传来的新 tag，否则 compose 仍指向旧镜像，升不上去。
		// 传来的版本必须在平台 tag 列表里且合法，防止任意字符串进入 .env / 镜像引用。
		if !s.storeVersionInPlatformTags(app, spec, typ, targetVersion) {
			targetVersion = strings.TrimSpace(installed.Version)
			if strings.Compare(targetVersion, ``) == 0 {
				targetVersion = app.Version // 老记录缺版本时用注册版本兜底
			}
		}
	}
	values := storeUpgradeValues(spec, installed)
	req := &StoreApplyRequest{
		Ident:                app.Ident,
		Type:                 typ,
		Channel:              app.Channel,
		Version:              targetVersion,
		Values:               values,
		CustomOptions:        storeUpgradeCustomOptions(spec, values),
		AIAccountUuid:        installed.AIAccountUuid,
		AIModel:              installed.AIModel,
		AutoStart:            storeInstalledRunning(installed, typ),
		Execute:              true,
		PermissionsConfirmed: true,
		InstalledBy:          operator,
		Upgrade:              true,
	}
	// docker：沿用现有编排文件。模板重新渲染会把用户改过的挂载路径 / 端口 /
	// 自定义服务还原成默认值，与「仅替换主程序」相悖。
	if strings.Compare(typ, StoreTypeDocker) == 0 {
		if compose, readErr := s.ReadInstalledCompose(installed.WorkDir); readErr == nil {
			req.ComposeOverride = compose
		}
	}
	targetVersion = strings.TrimSpace(targetVersion)
	toVersion = targetVersion
	taskID, err = s.ApplyStoreTask(app, req)
	if err != nil {
		return ``, err
	}
	recordStoreUpdateStart(&storedata.StoreUpdateStartParams{
		Installed: installed, Type: typ, FromVersion: fromVersion, ToVersion: targetVersion,
		Trigger: trigger, Operator: operator, TaskID: taskID,
	})
	return taskID, nil
}

// storeUpgradeApp 按安装记录定位商店应用：优先仓库键 + 标识，仓库已删 / 键为空
// 时退化为仅按标识匹配（与已安装列表的元数据回填同一口径）。
func (s *StoreService) storeUpgradeApp(installed *storedata.Installed) (*storedata.App, error) {
	repo := storeapprepo.New()
	query := &storedata.AppQueryRequest{Ident: &installed.Ident}
	if key := strings.TrimSpace(installed.RepoKey); strings.Compare(key, ``) != 0 {
		query.RepoKey = &key
		if app, err := repo.GetBy(query); err == nil && app != nil {
			return app, nil
		}
	}
	query.RepoKey = nil
	app, err := repo.GetBy(query)
	if err != nil || app == nil {
		return nil, fmt.Errorf(`应用 %s 已不在商店中（仓库源可能已删除或应用已下架），无法更新`, installed.Ident)
	}
	return app, nil
}

// storeUpgradeValues 从安装记录恢复应用选项取值。
// 只取应用描述声明过的键：AI 密钥 / 数据库账密等派生变量不参与表单回填，
// 由各自的绑定逻辑重新注入，避免把凭据当成普通选项写回。
func storeUpgradeValues(spec *StoreAppSpec, installed *storedata.Installed) map[string]string {
	if spec == nil || installed == nil || len(spec.Options) == 0 {
		return nil
	}
	recorded := storeInstalledVarMap(installed.Vars)
	values := make(map[string]string, len(spec.Options))
	for _, opt := range spec.Options {
		if value, ok := recorded[opt.Key]; ok && strings.Compare(value, ``) != 0 {
			values[opt.Key] = value
		}
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

// storeUpgradeCustomOptions 恢复「自定义取值」的选项键：安装时把 select 填成
// 枚举外的值（如自定义镜像版本 5.7）需要带上 custom 标记，否则必填 / 枚举校验
// 会把用户原来的取值判为非法，更新直接失败。
func storeUpgradeCustomOptions(spec *StoreAppSpec, values map[string]string) []string {
	if spec == nil || len(values) == 0 {
		return nil
	}
	var out []string
	for _, opt := range spec.Options {
		value, ok := values[opt.Key]
		if !ok || strings.Compare(value, ``) == 0 || strings.Compare(opt.Type, StoreOptionTypeSelect) != 0 {
			continue
		}
		if len(opt.Options) > 0 && !storeChoiceExists(opt.Options, value) {
			out = append(out, opt.Key)
		}
	}
	return out
}

// storeInstalledVarMap 解析安装记录的 KEY=VALUE 行（值可含 =，只按首个 = 切分）
func storeInstalledVarMap(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		key, value, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		if key = strings.TrimSpace(key); strings.Compare(key, ``) != 0 {
			out[key] = value
		}
	}
	return out
}

// storeUpgradePreserved 一键更新时沿用原记录的安装时间与 AI 绑定：
//   - 安装时间保留，卡片上的「已安装时长」不会因为更新被重置；
//   - 计划里解析不出 AI 账户（描述未声明 [ai] 或账户字段为空）时保留原绑定，
//     避免更新把已绑定的账户清空。
func storeUpgradePreserved(tc *storeTaskContext, aiUuid, aiModel string) (uint, string, string) {
	if tc == nil || !tc.req.Upgrade || tc.app == nil {
		return 0, aiUuid, aiModel
	}
	prev, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &tc.app.Ident})
	if err != nil || prev == nil {
		return 0, aiUuid, aiModel
	}
	if strings.Compare(aiUuid, ``) == 0 {
		aiUuid, aiModel = prev.AIAccountUuid, prev.AIModel
	}
	return prev.InstalledAt, aiUuid, aiModel
}

// storeInstalledRunning 更新前应用是否在运行：决定更新后是否拉起主程序
// （binary 重启 / docker 重建启动），原本停止的应用保持停止。
func storeInstalledRunning(installed *storedata.Installed, typ string) bool {
	if installed == nil {
		return false
	}
	if strings.Compare(typ, StoreTypeBinary) == 0 {
		switch storeSystemdActive(safeStoreUnitName(installed.Ident)) {
		case `running`, `starting`:
			return true
		}
		return false
	}
	state, _ := probeStoreRuntime(installed.WorkDir, nil)
	switch state {
	case `running`, `starting`, `unhealthy`:
		return true
	}
	return false
}
