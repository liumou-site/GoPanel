// store_database_install.go 商店应用安装期的数据库关联：实例选择校验、
// 随机账密生成与 DB_* 变量注入。声明层的解析与校验见 store_database.go。
//
// 应用在 app.toml 声明 [database]（types + 默认库名）后，安装表单强制从
// 「数据库管理」选择一个匹配类型的已有实例；MySQL/MariaDB/PostgreSQL 实例
// 幂等创建数据库与账号（账号/密码默认随机），Redis/valkey 实例复用实例自身
// 访问密码（无库/账号概念）；连接信息按绑定的变量名注入 compose 与 .env。
package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
)

// StoreApplyDatabase 安装时提交的数据库关联信息
type StoreApplyDatabase struct {
	Index        int    `json:"index"`         // 声明组下标（[[databases]] 多组时区分关联条目；单组缺省 0）
	InstanceUuid string `json:"instance_uuid"` // 数据库实例 UUID
	Name         string `json:"name"`          // 数据库名（空则取应用声明的默认库名）
	Username     string `json:"username"`      // 数据库用户名（空则随机生成）
	Password     string `json:"password"`      // 数据库密码（空则随机生成）
}

// StoreDatabaseLink 安装计划中展示的数据库关联概要（不回传密码，密码在 vars/.env 中）
type StoreDatabaseLink struct {
	InstanceUuid string `json:"instance_uuid"` // 实例 UUID
	InstanceName string `json:"instance_name"` // 实例名称
	Type         string `json:"type"`          // 实例类型（mysql / mariadb / postgresql / redis）
	From         string `json:"from"`          // 实例来源（local / remote）
	Host         string `json:"host"`          // 注入的连接地址（DB_HOST 或绑定变量）
	Port         uint   `json:"port"`          // 注入的端口（DB_PORT 或绑定变量）
	Name         string `json:"name"`          // 将创建的数据库名（Redis/valkey 关联为空）
	Username     string `json:"username"`      // 将创建的数据库用户名（Redis/valkey 关联为空）
}

// storeDatabaseResolve 安装期数据库关联解析结果（内部使用）
type storeDatabaseResolve struct {
	instance *databasemodel.Database // 选中的实例记录（执行期创建用）
	link     *StoreDatabaseLink      // 计划展示概要
	vars     map[string]string       // 注入的变量（变量名按声明绑定，值含密码）
	password string                  // 数据库密码（执行期创建用，不进展示概要）
}

// resolveStoreDatabases 解析安装请求中的数据库关联（只读校验，不创建资源）。
// 应用未声明数据库关联时返回 nil（忽略任何表单数据）；声明为多组时按组下标
// 匹配表单条目逐组解析，required=false（可选关联）且未选择实例的组跳过——
// 该组不注入数据库变量，应用回退到自身内置存储（如 SQLite）。
func (s *StoreService) resolveStoreDatabases(spec *StoreAppSpec, forms []StoreApplyDatabase) ([]*storeDatabaseResolve, error) {
	if len(spec.Databases) == 0 {
		return nil, nil
	}
	var res []*storeDatabaseResolve
	for i, group := range spec.Databases {
		var form *StoreApplyDatabase
		for j := range forms {
			if forms[j].Index == i && strings.Compare(forms[j].InstanceUuid, ``) != 0 {
				form = &forms[j]
				break
			}
		}
		one, err := s.resolveOneStoreDatabase(spec, group, form)
		if err != nil {
			return nil, err
		}
		if one != nil {
			res = append(res, one)
		}
	}
	if len(res) == 0 {
		return nil, nil
	}
	return res, nil
}

// resolveOneStoreDatabase 解析单组关联：未选实例时按 required 语义处理。
func (s *StoreService) resolveOneStoreDatabase(spec *StoreAppSpec, group *StoreDatabase, form *StoreApplyDatabase) (*storeDatabaseResolve, error) {
	if form == nil || strings.Compare(form.InstanceUuid, ``) == 0 {
		if group.Required {
			return nil, fmt.Errorf(`该应用需要关联数据库（%s），请选择「数据库管理」中的已有实例`,
				strings.Join(group.Types, ` / `))
		}
		return nil, nil
	}
	instance, err := dbservice.Svc.GetByUuid(form.InstanceUuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, fmt.Errorf(`数据库实例不存在或已被删除，请重新选择`)
		}
		return nil, err
	}
	if !storeTypeAllowed(instance.Type, group.Types) {
		return nil, fmt.Errorf(`数据库实例 %s 的类型为 %s，该应用仅支持关联 %s`,
			instance.Name, instance.Type, strings.Join(group.Types, ` / `))
	}
	// Redis/valkey 实例没有库与账号概念（逻辑库 0-15 不需要创建、ACL 不在面板
	// 管理范围）：不建库不建号，应用直接用实例的访问密码（requirepass）连接，
	// 因此仅注入 host / port / password 三个槽位
	if strings.Compare(databasemodel.NormalizeType(instance.Type), databasemodel.TypeRedis) == 0 {
		password, err := dbservice.Svc.DecryptInstancePassword(instance)
		if err != nil {
			return nil, err
		}
		host := storeInstanceHost(instance)
		return &storeDatabaseResolve{
			instance: instance,
			link: &StoreDatabaseLink{
				InstanceUuid: instance.Uuid,
				InstanceName: instance.Name,
				Type:         instance.Type,
				From:         instance.From,
				Host:         host,
				Port:         instance.Port,
			},
			vars: buildStoreDatabaseVars(group, map[string]string{
				`host`:     host,
				`port`:     strconv.FormatUint(uint64(instance.Port), 10),
				`password`: password,
			}),
			password: password,
		}, nil
	}
	name := strings.TrimSpace(form.Name)
	if strings.Compare(name, ``) == 0 {
		name = StoreDatabaseDefaultName(spec, group)
	}
	if !storeDBNamePattern.MatchString(name) {
		return nil, fmt.Errorf(`数据库名 %q 不合法（仅允许字母、数字、下划线，最长 64 字符）`, name)
	}
	username := strings.TrimSpace(form.Username)
	if strings.Compare(username, ``) == 0 {
		// 应用在 [database] 声明了默认用户名时优先采用（如 ipam-go 固定 ipam），
		// 未声明才随机生成；前端安装表单会按同一规则预填该默认值
		username = StoreDatabaseDefaultUser(group)
		if strings.Compare(username, ``) == 0 {
			if username, err = randomStoreDBUser(spec.Ident); err != nil {
				return nil, err
			}
		}
	}
	if !storeDBUserPattern.MatchString(username) {
		return nil, fmt.Errorf(`数据库用户名 %q 不合法（仅允许字母、数字、下划线，最长 32 字符）`, username)
	}
	switch databasemodel.NormalizeType(instance.Type) {
	case databasemodel.TypeMySQL:
		if dbservice.IsMysqlSystemUser(username) {
			return nil, fmt.Errorf(`数据库用户名 %s 为系统保留账号，请更换`, username)
		}
	case databasemodel.TypePostgresql:
		// postgres 为 PG 超级管理员，pg_ 前缀为系统角色保留
		if strings.EqualFold(username, `postgres`) || strings.HasPrefix(strings.ToLower(username), `pg_`) {
			return nil, fmt.Errorf(`数据库用户名 %s 为 PostgreSQL 系统保留账号，请更换`, username)
		}
	}
	password := strings.TrimSpace(form.Password)
	if strings.Compare(password, ``) == 0 {
		if password, err = randomStoreSecret(16); err != nil {
			return nil, fmt.Errorf(`生成随机密码失败: %w`, err)
		}
	}
	if !storeDBPasswordPattern.MatchString(password) {
		return nil, fmt.Errorf(`数据库密码不合法（8-64 位，仅允许字母与数字；限制字符集以规避编排文件与 .env 的转义问题）`)
	}
	host := storeInstanceHost(instance)
	link := &StoreDatabaseLink{
		InstanceUuid: instance.Uuid,
		InstanceName: instance.Name,
		Type:         instance.Type,
		From:         instance.From,
		Host:         host,
		Port:         instance.Port,
		Name:         name,
		Username:     username,
	}
	return &storeDatabaseResolve{
		instance: instance,
		link:     link,
		// 变量名按应用声明绑定（未绑定的槽位用默认 DB_* 名）
		vars: buildStoreDatabaseVars(group, map[string]string{
			`host`:     host,
			`port`:     strconv.FormatUint(uint64(instance.Port), 10),
			`name`:     name,
			`user`:     username,
			`password`: password,
		}),
		password: password,
	}, nil
}

// storeInstanceHost 返回注入给应用的数据库连接地址：远程实例取配置地址，
// 本机容器与宿主机实例注入 host.docker.internal（面板会自动为编排文件补
// extra_hosts 的 host-gateway 映射，应用容器经宿主机网关访问实例映射端口；
// 要求实例端口映射到 0.0.0.0 或网关地址，宿主机实例需监听非回环地址）
func storeInstanceHost(instance *databasemodel.Database) string {
	if strings.Compare(instance.From, databasemodel.FromRemote) == 0 {
		return instance.Address
	}
	return `host.docker.internal`
}

// randomStoreSecret 生成 n 位字母数字随机串（crypto/rand）
func randomStoreSecret(n int) (string, error) {
	const alphabet = `0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ`
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return ``, err
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

// randomStoreDBUser 生成随机数据库用户名：应用标识前缀（截断 8 位）+ 随机后缀，
// 如 wordpress_a8f3k2；保证命中用户名取值规则且不与常见手工账号冲突
func randomStoreDBUser(ident string) (string, error) {
	prefix := strings.ToLower(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 32
		default:
			return -1
		}
	}, ident))
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	if strings.Compare(prefix, ``) == 0 {
		prefix = `app`
	}
	suffix, err := randomStoreSecret(6)
	if err != nil {
		return ``, err
	}
	return prefix + `_` + strings.ToLower(suffix), nil
}
