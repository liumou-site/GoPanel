// store_database.go 商店应用的数据库关联（声明层）：[database] 单组与
// [[databases]] 多组段解析、变量名绑定与取值校验。多组用于一个应用同时
// 关联多类实例（如堡垒机同时关联 PostgreSQL 与 Redis）。
// 安装期的实例选择与创建见 store_database_install.go。
package service

import (
	"fmt"
	"regexp"
	"strings"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// storeDatabaseEnvDefaults 连接信息五个槽位的默认变量名：
// 应用未在 [database.env] 绑定时，对应槽位回退到这些内置名。
var storeDatabaseEnvDefaults = map[string]string{
	`host`:     `DB_HOST`,
	`port`:     `DB_PORT`,
	`name`:     `DB_NAME`,
	`user`:     `DB_USER`,
	`password`: `DB_PASSWORD`,
}

// storeDBEnvNamePattern 绑定变量名取值规则（合法环境变量标识符）
var storeDBEnvNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// 关联创建的库/账号取值规则：
//   - 库名/用户名：字母数字下划线（库名最长 64，用户名最长 32）；
//   - 密码：仅字母数字（8-64 位），规避 compose ${} 插值、.env 注释与 SQL 转义三类问题。
var (
	storeDBNamePattern     = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
	storeDBUserPattern     = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}$`)
	storeDBPasswordPattern = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)
)

// storeSanitizeDBName 把默认库名回退源（应用标识等）合法化为库名取值规则：
// 字母数字下划线以外的字符（如标识中的连字符）替换为下划线，截断到 64 位。
func storeSanitizeDBName(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > 64 {
		raw = raw[:64]
	}
	var sb strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteByte('_')
		}
	}
	return sb.String()
}

// normalizeStoreDatabases 规范化数据库关联声明：兼容 [database] 单组写法与
// [[databases]] 多组写法（一个应用需要同时关联多类实例时使用，如堡垒机同时
// 关联 PostgreSQL 与 Redis），两者不允许同时声明。未声明返回 nil。
func normalizeStoreDatabases(raw *appFileRaw, ident string) ([]*StoreDatabase, error) {
	if raw.Database != nil && len(raw.Databases) > 0 {
		return nil, fmt.Errorf(`[database] 与 [[databases]] 只能声明其一（单组用 [database]，多组用 [[databases]]）`)
	}
	raws := raw.Databases
	if raw.Database != nil {
		raws = []appDatabaseRaw{*raw.Database}
	}
	groups := make([]*StoreDatabase, 0, len(raws))
	for i := range raws {
		group, err := normalizeStoreDatabase(&raws[i], ident)
		if err != nil {
			return nil, err
		}
		if group != nil {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}
	if len(groups) > 1 {
		if err := rejectStoreDatabaseVarConflict(groups); err != nil {
			return nil, err
		}
	}
	return groups, nil
}

// normalizeStoreDatabase 规范化单组 [database] / [[databases]] 声明；空组返回 nil。
// types 仅允许 mysql / mariadb / postgresql / redis / valkey
// （mariadb 归 mysql 组、valkey 归 redis 组，同组实例互相兼容），空缺省 mysql/mariadb；
// 声明了 name 时立即校验，空则由安装期取应用 ident。
func normalizeStoreDatabase(raw *appDatabaseRaw, ident string) (*StoreDatabase, error) {
	if raw == nil {
		return nil, nil
	}
	types := make([]string, 0, len(raw.Types)+1)
	if t := strings.ToLower(strings.TrimSpace(raw.Type)); strings.Compare(t, ``) != 0 {
		types = append(types, t)
	}
	for _, t := range raw.Types {
		types = append(types, strings.ToLower(strings.TrimSpace(t)))
	}
	seen := map[string]bool{}
	final := make([]string, 0, len(types))
	for _, t := range types {
		if strings.Compare(t, ``) == 0 || seen[t] {
			continue
		}
		if !storeDatabaseTypeAllowed(t) {
			return nil, fmt.Errorf(`[database] types 不支持的数据库类型 %q（仅允许 mysql / mariadb / postgresql / redis / valkey）`, t)
		}
		seen[t] = true
		final = append(final, t)
	}
	if len(final) == 0 {
		final = []string{databasemodel.TypeMySQL, databasemodel.TypeMariaDB}
	}
	// 库名只有 SQL 类关联会用到：Redis/valkey 组没有库概念（面板只注入
	// host / port / password），不做校验也不回退，避免仅因 ident 含连字符
	// （如 ipam-go）导致整份描述解析失败。
	redisOnly := true
	for _, t := range final {
		if strings.Compare(databasemodel.NormalizeType(t), databasemodel.TypeRedis) != 0 {
			redisOnly = false
			break
		}
	}
	name := strings.TrimSpace(raw.Name)
	if !redisOnly {
		if strings.Compare(name, ``) == 0 {
			name = storeSanitizeDBName(ident)
		}
		if strings.Compare(name, ``) != 0 && !storeDBNamePattern.MatchString(name) {
			return nil, fmt.Errorf(`[database] name %q 不合法（仅允许字母、数字、下划线，最长 64 字符）`, raw.Name)
		}
	} else {
		name = ``
	}
	// 默认用户名只有 SQL 类关联会用到：Redis/valkey 组没有账号概念
	// （面板只注入 host / port / password），不校验也不保留。
	user := strings.TrimSpace(raw.User)
	if !redisOnly {
		if strings.Compare(user, ``) != 0 && !storeDBUserPattern.MatchString(user) {
			return nil, fmt.Errorf(`[database] user %q 不合法（仅允许字母、数字、下划线，最长 32 字符）`, raw.User)
		}
	} else {
		user = ``
	}
	env, err := normalizeStoreDatabaseEnv(raw.Env)
	if err != nil {
		return nil, err
	}
	return &StoreDatabase{Types: final, Name: name, User: user, Required: raw.Required, Env: env}, nil
}

// normalizeStoreDatabaseEnv 规范化连接信息绑定的变量名：
// 空槽位保持空（安装期回退默认名 DB_*）；声明的名字必须是合法环境变量
// 标识符，且不同槽位不允许绑定同一个变量名（否则同名变量值会互相冲突）。
func normalizeStoreDatabaseEnv(raw *appDatabaseEnvRaw) (StoreDatabaseEnv, error) {
	env := StoreDatabaseEnv{}
	if raw == nil {
		return env, nil
	}
	declared := map[string]bool{}
	for slot, name := range map[string]string{
		`host`:     strings.TrimSpace(raw.Host),
		`port`:     strings.TrimSpace(raw.Port),
		`name`:     strings.TrimSpace(raw.Name),
		`user`:     strings.TrimSpace(raw.User),
		`password`: strings.TrimSpace(raw.Password),
	} {
		if strings.Compare(name, ``) == 0 {
			continue
		}
		if !storeDBEnvNamePattern.MatchString(name) {
			return env, fmt.Errorf(`[database.env] %s 绑定的变量名 %q 不合法（须为字母、数字、下划线组成的环境变量名）`, slot, name)
		}
		if declared[name] {
			return env, fmt.Errorf(`[database.env] 变量名 %q 被多个参数绑定，请检查 host / port / name / user / password`, name)
		}
		declared[name] = true
		switch slot {
		case `host`:
			env.Host = name
		case `port`:
			env.Port = name
		case `name`:
			env.Name = name
		case `user`:
			env.User = name
		case `password`:
			env.Password = name
		}
	}
	return env, nil
}

// storeTypeAllowed 判断实例类型是否在应用声明的可关联类型内
// （mariadb 与 mysql、valkey 与 redis 归同组，声明任一即可关联两者）
func storeTypeAllowed(instanceType string, allowed []string) bool {
	normalized := databasemodel.NormalizeType(instanceType)
	for _, t := range allowed {
		if strings.Compare(databasemodel.NormalizeType(t), normalized) == 0 {
			return true
		}
	}
	return false
}

// StoreDatabaseDefaultName 返回关联库的默认库名：声明值 → 应用 ident
func StoreDatabaseDefaultName(spec *StoreAppSpec, group *StoreDatabase) string {
	if group != nil && strings.Compare(group.Name, ``) != 0 {
		return group.Name
	}
	return spec.Ident
}

// StoreDatabaseDefaultUser 返回关联账号的默认用户名：声明值 → 空（空表示安装时随机生成）
func StoreDatabaseDefaultUser(group *StoreDatabase) string {
	if group != nil {
		return group.User
	}
	return ``
}
