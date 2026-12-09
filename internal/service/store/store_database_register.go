// store_database_register.go 商店安装数据库类应用后的自动纳管：
// 安装成功后把该容器注册为「数据库管理」的本机容器实例（幂等，已存在即跳过），
// 使安装完成即可在数据库模块直接建库/建账号/备份，无需再手工录入连接信息。
package service

import (
	"strconv"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"

	"go.uber.org/zap"
)

// storeDBInstanceDef 数据库类应用的实例注册定义。
type storeDBInstanceDef struct {
	dbType       string   // 实例类型（mysql/mariadb/postgresql/redis/mongodb）
	adminUser    string   // 管理账号（redis 免密场景仅用于展示，取 ACL default）
	passwordKeys []string // 安装参数中保存管理密码的候选变量名（按序取首个非空；空=无密码）
	defaultPort  uint     // 默认宿主机端口（安装参数缺 HOST_PORT 时回退）
}

// storeDBInstanceDefs 支持自动注册的商店应用（与应用商店 apps/ 的 ident 对应）。
// 密码变量名给出多候选：不同应用描述对同一镜像的安装参数命名不完全一致，
// 按序取首个非空值兜底。
var storeDBInstanceDefs = map[string]storeDBInstanceDef{
	`mysql`: {dbType: databasemodel.TypeMySQL, adminUser: `root`,
		passwordKeys: []string{`ROOT_PASSWORD`}, defaultPort: 3306},
	`mariadb`: {dbType: databasemodel.TypeMariaDB, adminUser: `root`,
		passwordKeys: []string{`ROOT_PASSWORD`}, defaultPort: 3306},
	`postgresql`: {dbType: databasemodel.TypePostgresql, adminUser: `postgres`,
		passwordKeys: []string{`DB_PASSWORD`, `POSTGRES_PASSWORD`}, defaultPort: 5432},
	`redis`: {dbType: databasemodel.TypeRedis, adminUser: `default`,
		passwordKeys: []string{`PASSWORD`, `REDIS_PASSWORD`}, defaultPort: 6379},
	`valkey`: {dbType: databasemodel.TypeRedis, adminUser: `default`,
		passwordKeys: []string{`PASSWORD`, `REDIS_PASSWORD`}, defaultPort: 6379},
	`mongodb`: {dbType: databasemodel.TypeMongodb, adminUser: `root`,
		passwordKeys: []string{`MONGO_INITDB_ROOT_PASSWORD`, `MONGO_ROOT_PASSWORD`, `MONGO_PASSWORD`}, defaultPort: 27017},
}

// maybeRegisterStoreDBInstance 应用安装成功后自动注册数据库实例（失败仅记日志，不阻断安装结果）。
//
// 实例形态与手工纳管容器完全一致：From=local，Address=容器名（${STORE_APP_IDENT}），
// Port=安装参数 HOST_PORT（经 127.0.0.1 可达），密码取安装参数（加密落库）。
// version 为本次安装版本（按 tag 安装的开源应用为所选 tag）。
func maybeRegisterStoreDBInstance(ident string, version string, vars map[string]string) {
	def, ok := storeDBInstanceDefs[strings.ToLower(strings.TrimSpace(ident))]
	if !ok {
		return
	}
	name := strings.TrimSpace(ident)
	if _, err := dbservice.Svc.Get(name); err == nil {
		logger.Info(`数据库实例已存在，跳过商店应用自动注册`, zap.String(`instance`, name))
		return
	}
	port := def.defaultPort
	if raw := strings.TrimSpace(vars[`HOST_PORT`]); strings.Compare(raw, ``) != 0 {
		if parsed, err := strconv.ParseUint(raw, 10, 32); err == nil && parsed > 0 {
			port = uint(parsed)
		}
	}
	create := &databasemodel.DatabaseCreate{
		Name:        name,
		Type:        def.dbType,
		From:        databasemodel.FromLocal,
		Version:     strings.TrimSpace(version),
		Address:     name, // compose 约定 container_name = ${STORE_APP_IDENT}
		Port:        port,
		Username:    def.adminUser,
		Password:    storeVarFirstNonEmpty(vars, def.passwordKeys),
		Description: `由应用商店安装自动注册（容器 ` + name + `）`,
	}
	view, err := dbservice.Svc.Create(create)
	if err != nil {
		// 连接测试未通过（如容器仍在初始化）时退化为直写实例记录，
		// 避免自动注册静默丢失；直写也失败才放弃并告警
		logger.Warn(`商店应用自动注册数据库实例连接测试未通过，改为直写实例记录`,
			zap.String(`ident`, ident), zap.String(`instance`, name), zap.Error(err))
		if _, derr := dbservice.Svc.CreateDirect(create); derr != nil {
			logger.Warn(`商店应用自动注册数据库实例失败`,
				zap.String(`ident`, ident), zap.String(`instance`, name), zap.Error(derr))
		}
		return
	}
	logger.Info(`商店应用已自动注册数据库实例`,
		zap.String(`ident`, ident), zap.String(`instance_uuid`, view.Uuid), zap.String(`instance`, name))
}

// storeVarFirstNonEmpty 按候选变量名顺序取首个非空值（无命中返回空串）
func storeVarFirstNonEmpty(vars map[string]string, keys []string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(vars[key]); strings.Compare(value, ``) != 0 {
			return value
		}
	}
	return ``
}
