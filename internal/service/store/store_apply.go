// store_apply.go 商店应用安装 / 升级的**预览**路径（dry-run）：
// 渲染计划并返回安装结果预览，不落盘、不启动、不建资产。
// 实际安装统一走任务中心路径（store_task.go，步骤含防火墙放行、
// 数据库关联、启动容器、创建后端节点与上游）；本文件保留
// applyStoreDatabases 供任务路径复用。结构体见 store_install_types.go。
package service

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// ApplyStore 安装/升级应用的 dry-run 预览：校验规格 → 渲染计划 → 返回结果。
// 不执行任何落盘与资产创建（execute=true 的安装由 ApplyStoreTask 任务化执行）。
func (s *StoreService) ApplyStore(app *storedata.App, req *StoreApplyRequest) (*StoreInstallResult, error) {
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, err
	}
	if err := CheckStoreArch(spec); err != nil {
		return nil, err
	}
	if err := CheckStoreChannel(spec, req.Channel); err != nil {
		return nil, err
	}
	if err := CheckStoreRequired(spec, req.Values, storeCustomSet(req.CustomOptions)); err != nil {
		return nil, err
	}
	// 部署类型：多类型应用由用户选择（Type 为空取主类型，兼容既有调用）
	typ, err := resolveStoreInstallType(spec, req.Type)
	if err != nil {
		return nil, err
	}
	req.Type = typ
	if strings.Compare(typ, StoreTypeDocker) == 0 {
		if err := checkStoreDockerEngine(); err != nil {
			return nil, err
		}
	}
	// 二进制应用：dry-run 只返回计划确认信息（不渲染 compose）
	if strings.Compare(typ, StoreTypeBinary) == 0 {
		plan, err := s.buildBinaryInstallPlan(app, spec, req)
		if err != nil {
			return nil, err
		}
		return &StoreInstallResult{
			Ident:     app.Ident,
			Type:      typ,
			Version:   plan.Version,
			Compose:   ``,
			WorkDir:   plan.Binary.WorkDir,
			AppliedAt: util.ToUint(time.Now().Unix()),
		}, nil
	}
	// 原生包应用：dry-run 只返回包格式 / 地址 / 服务确认信息
	if strings.Compare(typ, StoreTypePackage) == 0 {
		plan, err := s.buildPackageInstallPlan(app, spec, req)
		if err != nil {
			return nil, err
		}
		return &StoreInstallResult{
			Ident:     app.Ident,
			Type:      typ,
			Version:   plan.Version,
			Compose:   ``,
			WorkDir:   plan.Package.WorkDir,
			AppliedAt: util.ToUint(time.Now().Unix()),
		}, nil
	}
	// 数据库关联：整次安装只解析一次，保证计划渲染与实际创建的随机账密一致
	dbRes, err := s.resolveStoreDatabases(spec, req.Databases)
	if err != nil {
		return nil, err
	}
	plan, err := s.buildInstallPlan(app, spec, req, dbRes)
	if err != nil {
		return nil, err
	}
	values := storeVariablesOf(plan.Vars)
	aiUuid, aiModel := aiBindingOf(plan.AI)
	return &StoreInstallResult{
		Ident:         app.Ident,
		Type:          typ,
		Version:       plan.Version,
		Compose:       plan.Compose,
		Edited:        strings.Compare(strings.TrimSpace(req.ComposeOverride), ``) != 0,
		WorkDir:       filepath.Dir(plan.EnvFile),
		EnvFile:       plan.EnvFile,
		Example:       plan.ExampleFile,
		Vars:          formatStoreVars(values),
		AppliedAt:     util.ToUint(time.Now().Unix()),
		AIAccountUuid: aiUuid,
		AIModel:       aiModel,
	}, nil
}

// applyStoreDatabases 执行数据库关联创建（幂等）；res 为空时直接返回。
// 逐组执行并汇总日志，按实例类型分发：MySQL/MariaDB 与 PostgreSQL 建库建账号
// （返回登记的库 / 账号记录 UUID，落库到安装记录供卸载联动删除），
// Redis/valkey 仅确认连通（不建库，不入清单）；任一组失败即中止（不启动应用）。
func (s *StoreService) applyStoreDatabases(res []*storeDatabaseResolve) ([]*storedata.InstalledDBLink, string, error) {
	if len(res) == 0 {
		return nil, ``, nil
	}
	links := make([]*storedata.InstalledDBLink, 0, len(res))
	logs := make([]string, 0, len(res))
	fail := func(format string, args ...any) ([]*storedata.InstalledDBLink, string, error) {
		msg := fmt.Sprintf(format, args...)
		return links, strings.Join(append(logs, msg), "\n"), fmt.Errorf(`%s`, msg)
	}
	for _, one := range res {
		switch databasemodel.NormalizeType(one.instance.Type) {
		case databasemodel.TypeRedis:
			if err := dbservice.Svc.StoreRedisEnsure(one.instance); err != nil {
				return fail(`Redis 实例连通确认失败（实例 %s）: %v`, one.link.InstanceName, err)
			}
			logs = append(logs, fmt.Sprintf(`Redis 实例关联成功：实例 %s（%s:%d）可达，应用使用实例访问密码连接，连接信息已注入编排与 .env`,
				one.link.InstanceName, one.link.Host, one.link.Port))
		case databasemodel.TypePostgresql:
			dbUuid, userUuid, err := dbservice.Svc.StorePostgresqlEnsure(one.instance, one.link.Name, one.link.Username, one.password)
			if err != nil {
				return fail(`数据库关联失败（实例 %s / 库 %s）: %v`, one.link.InstanceName, one.link.Name, err)
			}
			links = append(links, &storedata.InstalledDBLink{
				InstanceUuid: one.instance.Uuid, InstanceName: one.link.InstanceName,
				Type: one.link.Type, Name: one.link.Name, Username: one.link.Username,
				DBUuid: dbUuid, UserUuid: userUuid,
			})
			logs = append(logs, fmt.Sprintf(`数据库关联成功：实例 %s 创建库 %s，账号 %s`,
				one.link.InstanceName, one.link.Name, one.link.Username))
		default:
			dbUuid, userUuid, err := dbservice.Svc.StoreMySQLEnsure(one.instance, one.link.Name, one.link.Username, one.password)
			if err != nil {
				return fail(`数据库关联失败（实例 %s / 库 %s）: %v`, one.link.InstanceName, one.link.Name, err)
			}
			links = append(links, &storedata.InstalledDBLink{
				InstanceUuid: one.instance.Uuid, InstanceName: one.link.InstanceName,
				Type: one.link.Type, Name: one.link.Name, Username: one.link.Username,
				DBUuid: dbUuid, UserUuid: userUuid,
			})
			logs = append(logs, fmt.Sprintf(`数据库关联成功：实例 %s 创建库 %s，账号 %s@%%`,
				one.link.InstanceName, one.link.Name, one.link.Username))
		}
	}
	return links, strings.Join(logs, "\n"), nil
}
