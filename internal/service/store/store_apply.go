// store_apply.go 商店应用安装 / 升级的**执行**路径：落盘、关联数据库、启动容器。
// 与 store_install.go 分离仅为控制单文件行数（门禁上限 250 行）；
// dry-run 计划构建见 store_install.go，结构体见 store_install_types.go。
package service

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	databasemodel "cnb.cool/liumou.site/GoPanel/internal/model/database"
	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
	dbservice "cnb.cool/liumou.site/GoPanel/internal/service/database"
	"go.uber.org/zap"
)

// ApplyStore 安装/升级应用：渲染模板 → 落盘 → 关联数据库 → （可选）原生启动容器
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
	result := &StoreInstallResult{
		Ident:     app.Ident,
		Version:   app.Version,
		Compose:   plan.Compose,
		Edited:    strings.TrimSpace(req.ComposeOverride) != ``,
		WorkDir:   filepath.Dir(plan.EnvFile),
		EnvFile:   plan.EnvFile,
		Example:   plan.ExampleFile,
		Vars:      formatStoreVars(values),
		AppliedAt: uint(time.Now().Unix()),
	}
	if !req.Execute {
		return result, nil
	}
	// 挂载目录权限：按声明的 uid:gid（数字 ID 或英文名称）准备宿主机目录（容器内非 root 用户需要写权限）
	mountLogs, mountWarnings := prepareStoreMountDirs(plan.Mounts)
	// 同步开放防火墙端口（用户勾选）：先放行再启动容器，失败仅记日志不阻塞安装
	firewallPorts := resolveStoreFirewallPorts(req.Ports, plan.Vars)
	firewallLogs, _ := s.openStorePortsFirewall(firewallPorts)
	// 数据库关联创建：先备好库与账号再启动容器（幂等；失败时不启动应用）
	dbLogs, err := s.applyStoreDatabases(dbRes)
	if err != nil {
		result.Logs = joinStoreLogs(formatStoreMountLogs(mountLogs, mountWarnings), firewallLogs, dbLogs)
		if recErr := repositorySetStoreInstalled(app.Id, result, req.InstalledBy); recErr != nil {
			logger.Warn(`记录商店应用安装结果失败`, zap.String(`ident`, app.Ident), zap.Error(recErr))
		}
		logger.Error(`商店应用关联数据库失败`,
			zap.String(`ident`, app.Ident),
			zap.String(`output`, truncateStoreOutput(result.Logs)),
			zap.Error(err),
		)
		return result, err
	}
	startLogs, err := s.startStoreCompose(plan, req.AutoStart)
	result.Logs = joinStoreLogs(formatStoreMountLogs(mountLogs, mountWarnings), firewallLogs, dbLogs, startLogs)
	result.Executed = req.AutoStart && plan.Compose != ``
	if recErr := repositorySetStoreInstalled(app.Id, result, req.InstalledBy); recErr != nil {
		logger.Warn(`记录商店应用安装结果失败`, zap.String(`ident`, app.Ident), zap.Error(recErr))
	}
	if err != nil {
		logger.Error(`启动商店应用容器失败`,
			zap.String(`ident`, app.Ident),
			zap.String(`version`, app.Version),
			zap.String(`work_dir`, result.WorkDir),
			zap.String(`output`, truncateStoreOutput(result.Logs)),
			zap.Error(err),
		)
		return result, err
	}
	// 数据库类应用（mysql/mariadb/postgresql/redis/valkey）安装成功后自动注册为
	// 数据库实例（幂等，已存在跳过；失败仅记日志不影响安装结果）
	maybeRegisterStoreDBInstance(app.Ident, app.Version, plan.Vars)
	// 用户勾选「添加到上游」的端口自动创建上游资产并关联应用（幂等，已存在跳过；
	// 失败仅记日志不影响安装结果），反向代理即可直接绑定该应用后端
	s.ensureAppUpstreams(app.Ident, req.Ports, plan.Vars)
	logger.Info(`商店应用安装完成`, zap.String(`ident`, app.Ident), zap.String(`version`, app.Version))
	return result, nil
}

// applyStoreDatabases 执行数据库关联创建（幂等）；res 为空时直接返回。
// 逐组执行并汇总日志，按实例类型分发：MySQL/MariaDB 与 PostgreSQL 建库建账号，
// Redis/valkey 仅确认连通；任一组失败即中止（不启动应用）。
func (s *StoreService) applyStoreDatabases(res []*storeDatabaseResolve) (string, error) {
	if len(res) == 0 {
		return ``, nil
	}
	logs := make([]string, 0, len(res))
	fail := func(format string, args ...any) (string, error) {
		msg := fmt.Sprintf(format, args...)
		return strings.Join(append(logs, msg), "\n"), fmt.Errorf(`%s`, msg)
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
			if err := dbservice.Svc.StorePostgresqlEnsure(one.instance, one.link.Name, one.link.Username, one.password); err != nil {
				return fail(`数据库关联失败（实例 %s / 库 %s）: %v`, one.link.InstanceName, one.link.Name, err)
			}
			logs = append(logs, fmt.Sprintf(`数据库关联成功：实例 %s 创建库 %s，账号 %s`,
				one.link.InstanceName, one.link.Name, one.link.Username))
		default:
			if err := dbservice.Svc.StoreMySQLEnsure(one.instance, one.link.Name, one.link.Username, one.password); err != nil {
				return fail(`数据库关联失败（实例 %s / 库 %s）: %v`, one.link.InstanceName, one.link.Name, err)
			}
			logs = append(logs, fmt.Sprintf(`数据库关联成功：实例 %s 创建库 %s，账号 %s@%%`,
				one.link.InstanceName, one.link.Name, one.link.Username))
		}
	}
	return strings.Join(logs, "\n"), nil
}
