// store_install_inputs.go 安装计划的输入推导：版本、变量表、AI 账户绑定与派生告警。
//
// 从 store_install.go 的 buildInstallPlan 拆出（funlen 门禁）：这一段只做
// 「请求 + 应用描述 → 版本 / 变量 / 告警」的推导，既不碰编排渲染也不落盘，
// 与后面的挂载 / 注入 / 写文件链路互不交织。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storePendingVersion 安装任务创建时的记录版本：优先用户在向导中选定的版本
// tag，其次渠道滚动标签（开发版 dev 等），最后才回退应用注册版本 ——
// 已安装卡片展示的就是这条记录，不能拿描述文件的兜底版本冒充用户的选择。
func storePendingVersion(app *storedata.App, req *StoreApplyRequest) string {
	if app == nil {
		return ``
	}
	if tag := strings.TrimSpace(req.Version); strings.Compare(tag, ``) != 0 {
		return tag
	}
	if spec, err := ParseStoreApp([]byte(app.Spec)); err == nil {
		if rolling := storeChannelRollingTag(spec, req.Channel); strings.Compare(rolling, ``) != 0 {
			return rolling
		}
	}
	return app.Version
}

// installInputs 安装与预览共用的版本与变量推导结果。
type installInputs struct {
	version  string            // 本次安装版本（tag / 镜像派生 tag / 描述版本）
	vars     map[string]string // 变量表（含 AI 账户注入与自定义环境变量）
	aiRes    *storeAIResolve   // AI 平台账户绑定概要（未绑定时为 nil）
	warnings []string          // 非阻断提示（版本回退 / 缺模板 / PG 数据目录等）
}

// resolveInstallInputs 推导安装版本与变量表：
//   - 版本：请求指定 tag → 平台最新 tag → 应用注册版本（回退只记告警，不阻断）；
//   - 变量：模板变量 + 渠道覆盖 + 数据库关联 + AI 账户注入 + 自定义环境变量；
//   - 告警：缺 compose 模板、PostgreSQL 18+ 数据目录布局等提示。
func resolveInstallInputs(
	app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest, dbRes []*storeDatabaseResolve,
) (*installInputs, error) {
	// 安装版本：请求携带 version 时校验存在性；未携带时优先平台最新 tag，
	// 平台不可用则回退应用注册版本（回退只记告警，不阻断安装）。
	// Docker 一键更新不走 tag 解析：版本沿用安装记录，镜像内容由远程摘要检测，
	// 更新任务只重新拉取当前引用的镜像，不能再被平台「最新 tag」改写。
	var version string
	var versionWarnings []string
	if req.Upgrade && strings.EqualFold(req.Type, StoreTypeDocker) {
		version = strings.TrimSpace(req.Version)
	} else {
		resolved, resolvedWarnings, resolveErr := resolveStoreAppVersion(app, spec, req)
		if resolveErr != nil {
			return nil, resolveErr
		}
		version, versionWarnings = resolved, resolvedWarnings
	}
	warnings := append([]string{}, versionWarnings...)
	if strings.Compare(spec.Compose, ``) == 0 {
		warnings = append(warnings, `该应用未提供 compose 模板，安装后需手动补充编排文件`)
	}
	// AI 平台账户绑定：校验已验证账户并生成注入变量（预览与执行共用同一路径）
	aiRes, err := resolveStoreAI(spec, req)
	if err != nil {
		return nil, err
	}
	vars := buildInstallVars(spec, req, dbRes, version)
	// 描述把 tag 写死（未引用 ${STORE_IMAGE_TAG}）时按本次安装版本兜底改写：
	// .env 的 CHANNEL_IMAGE 必须与实际拉取的镜像一致，否则界面选的版本形同虚设
	if applyStoreChannelImageTag(vars, storeChannelImageTarget(spec, req.Channel, version)) {
		warnings = append(warnings, storeImageTagOverrideWarning(vars))
	}
	if aiRes != nil {
		for key, value := range aiRes.vars {
			vars[key] = value
		}
	}
	// 渠道滚动标签（开发版 dev 等）：安装记录版本直接取该标签 ——
	// 这类标签不是版本形，无法从镜像地址反推，且开发版本就不跟随平台版本 tag
	if rolling := storeChannelRollingTag(spec, req.Channel); strings.Compare(rolling, ``) != 0 {
		version = rolling
	}
	// 未显式选择 tag 时：从最终渠道镜像提取版本形 tag 作为安装版本
	// （商店描述 version 与实际镜像脱节时展示实际版本，如自定义 PG_VERSION=18）；
	// 与描述版本不同时同步覆盖 STORE_APP_VERSION，模板引用与安装记录保持一致
	if strings.Compare(version, ``) == 0 {
		if imageVersion := storeImageVersionTag(vars[storeVarChannelImage]); strings.Compare(imageVersion, ``) != 0 {
			version = imageVersion
			if strings.Compare(version, spec.Version) != 0 {
				vars[builtinStoreVarPrefix+`APP_VERSION`] = version
			}
		}
	}
	// PostgreSQL 18+ 数据目录布局变更检测：旧挂载会导致容器拒绝启动
	if warning := storePostgresDataDirWarning(spec, vars); strings.Compare(warning, ``) != 0 {
		warnings = append(warnings, warning)
	}
	return &installInputs{version: version, vars: vars, aiRes: aiRes, warnings: warnings}, nil
}
