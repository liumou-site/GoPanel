// docker_credentials.go 容器数据库管理凭据解析（纳管自动填充账号密码）。
//
// 优先级（用户口径）：
//  1. 容器详情环境变量（Config.Env）：官方镜像与 1Panel 部署均通过
//     MYSQL_ROOT_PASSWORD / POSTGRES_PASSWORD / MONGO_INITDB_ROOT_* 等注入；
//  2. 启动命令参数（Config.Cmd）：如 Redis 的 --requirepass；
//  3. 挂载宿主机目录中的 1Panel .env：官方 compose 部署在应用目录
//     （/opt/1panel/apps/<app>/<name>/.env）持久化 root_password / password。
package database

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/moby/moby/api/types/container"
)

// containerCredentials 容器数据库管理凭据。
type containerCredentials struct {
	Username  string
	Password  string
	InitialDB string
}

// credentialsFromContainer 从容器详情解析管理凭据（环境变量 → 启动参数 → 1Panel .env）。
func credentialsFromContainer(dbType string, c container.InspectResponse) containerCredentials {
	if c.Config == nil {
		return containerCredentials{}
	}
	// 1. 环境变量（优先）
	env := make(map[string]string, len(c.Config.Env))
	for _, e := range c.Config.Env {
		if k, v, ok := strings.Cut(e, `=`); ok {
			env[strings.ToLower(strings.TrimSpace(k))] = v
		}
	}
	cred := credFromEnv(dbType, env)

	// 2. 启动命令参数兜底（如 Redis --requirepass）
	if strings.Compare(cred.Password, ``) == 0 {
		cred.merge(credFromArgs(dbType, c.Config.Cmd))
	}

	// 3. 1Panel .env 兜底
	if strings.Compare(cred.Password, ``) == 0 {
		cred.merge(credFromPanelEnv(dbType, c.Mounts))
	}
	return cred
}

// merge 以「空字段才补」方式合并，不覆盖已有值。
func (c *containerCredentials) merge(other containerCredentials) {
	if strings.Compare(c.Username, ``) == 0 {
		c.Username = other.Username
	}
	if strings.Compare(c.Password, ``) == 0 {
		c.Password = other.Password
	}
	if strings.Compare(c.InitialDB, ``) == 0 {
		c.InitialDB = other.InitialDB
	}
}

// credFromEnv 按数据库类型从环境变量读取凭据。
func credFromEnv(dbType string, env map[string]string) containerCredentials {
	switch dbType {
	case `mysql`, `mariadb`:
		// 官方 MySQL / MariaDB 镜像的 root 密码变量名不同
		pwd := env[`mysql_root_password`]
		if strings.Compare(pwd, ``) == 0 {
			pwd = env[`mariadb_root_password`]
		}
		if strings.Compare(pwd, ``) != 0 {
			return containerCredentials{Username: `root`, Password: pwd}
		}
		// 普通初始化用户（非 root，仍可用于纳管）
		user := env[`mysql_user`]
		if strings.Compare(user, ``) == 0 {
			user = env[`mariadb_user`]
		}
		pwd = env[`mysql_password`]
		if strings.Compare(pwd, ``) == 0 {
			pwd = env[`mariadb_password`]
		}
		return containerCredentials{Username: user, Password: pwd}
	case `postgresql`:
		return containerCredentials{
			Username:  valueOr(env[`postgres_user`], `postgres`),
			Password:  env[`postgres_password`],
			InitialDB: env[`postgres_db`],
		}
	case `redis`:
		// 官方 Redis 镜像无密码环境变量；部分部署（含 1Panel 新版）使用 REDIS_PASSWORD
		return containerCredentials{Password: env[`redis_password`]}
	case `mongodb`:
		return containerCredentials{
			Username:  env[`mongo_initdb_root_username`],
			Password:  env[`mongo_initdb_root_password`],
			InitialDB: `admin`,
		}
	default:
		return containerCredentials{}
	}
}

// credFromArgs 从启动命令参数读取凭据（Redis --requirepass 等）。
func credFromArgs(dbType string, args []string) containerCredentials {
	if strings.Compare(dbType, `redis`) == 0 {
		for i, a := range args {
			switch {
			case strings.HasPrefix(a, `--requirepass=`):
				return containerCredentials{Password: strings.TrimPrefix(a, `--requirepass=`)}
			case strings.Compare(a, `--requirepass`) == 0 && i+1 < len(args):
				return containerCredentials{Password: args[i+1]}
			}
		}
	}
	return containerCredentials{}
}

// credFromPanelEnv 从挂载宿主机目录读取 1Panel .env。
func credFromPanelEnv(dbType string, mounts []container.MountPoint) containerCredentials {
	for _, path := range panelEnvCandidatePaths(mounts) {
		// #nosec G304 -- 路径为候选清单内的固定容器内路径（panelEnvCandidatePaths）
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		return credFromPanelEnvContent(dbType, string(data))
	}
	return containerCredentials{}
}

// panelEnvCandidatePaths 由挂载点推导 .env 候选路径：
// 1Panel 挂载源形如 /opt/1panel/apps/mysql/mysql/{conf,data,log}，
// .env 位于其上一级应用目录；同时尝试挂载源本身（直接挂载应用目录时）。
func panelEnvCandidatePaths(mounts []container.MountPoint) []string {
	seen := map[string]bool{}
	paths := make([]string, 0, 6)
	add := func(p string) {
		if strings.Compare(p, ``) == 0 || strings.Compare(p, `.`) == 0 || seen[p] {
			return
		}
		seen[p] = true
		paths = append(paths, p)
	}
	for _, m := range mounts {
		if strings.Compare(string(m.Type), `bind`) != 0 || strings.Compare(m.Source, ``) == 0 {
			continue
		}
		src := filepath.Clean(m.Source)
		add(filepath.Join(src, `.env`))
		// 挂载源为 conf/data/log 等子目录时，.env 在上一级；
		// 最多上溯 2 层（覆盖 apps/<app>/<name> 结构）
		dir := src
		for i := 0; i < 2; i++ {
			dir = filepath.Dir(dir)
			add(filepath.Join(dir, `.env`))
		}
	}
	return paths
}

// credFromPanelEnvContent 解析 1Panel .env 文本并按类型取凭据。
func credFromPanelEnvContent(dbType, content string) containerCredentials {
	vals := parseEnvFile(content)
	switch dbType {
	case `mysql`, `mariadb`:
		return containerCredentials{Username: `root`, Password: vals[`root_password`]}
	case `postgresql`:
		return containerCredentials{
			Username:  valueOr(vals[`username`], `postgres`),
			Password:  vals[`password`],
			InitialDB: vals[`database`],
		}
	case `redis`:
		return containerCredentials{Password: vals[`password`]}
	case `mongodb`:
		return containerCredentials{
			Username:  valueOr(vals[`username`], `root`),
			Password:  vals[`root_password`],
			InitialDB: `admin`,
		}
	default:
		return containerCredentials{}
	}
}

// parseEnvFile 解析 KEY=VALUE 文件（忽略注释/空行，去值两侧引号，兼容 export 前缀）。
func parseEnvFile(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		line = strings.TrimPrefix(line, `export `)
		k, v, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		// 去成对引号（单/双引号）
		if len(v) >= 2 &&
			((v[0] == '"' && v[len(v)-1] == '"') ||
				(v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		out[strings.ToLower(k)] = v
	}
	return out
}

// valueOr 空值时返回默认值。
func valueOr(v, fallback string) string {
	if strings.Compare(v, ``) == 0 {
		return fallback
	}
	return v
}
