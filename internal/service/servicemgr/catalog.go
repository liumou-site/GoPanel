package servicemgr

// catalog.go 可扩展的服务清单。
//
// 新增服务只需在此追加条目（服务名、候选 unit、候选二进制、版本命令参数、
// 配置文件、站点目录、容器镜像关键字），状态查询/配置探测/生命周期操作零改动。

import (
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// catalog 服务清单（按展示顺序）
var catalog = []*servicemgrdata.Entry{
	{
		Name:        `nginx`,
		DisplayName: `NGINX`,
		Description: `高性能 Web 服务器 / 反向代理`,
		Units:       []string{`nginx.service`},
		Binaries:    []string{`/usr/sbin/nginx`, `/usr/local/nginx/sbin/nginx`, `/usr/bin/nginx`},
		VersionArgs: []string{`-v`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/nginx/nginx.conf`, Description: `NGINX 主配置文件`},
		},
		SiteDirs:   []string{`/etc/nginx/conf.d`, `/etc/nginx/sites-enabled`},
		ImageHints: []string{`nginx`},
	},
	{
		Name:        `openresty`,
		DisplayName: `OpenResty`,
		Description: `集成 LuaJIT 的 Nginx 发行版（Web 服务器 / 反向代理）`,
		Units:       []string{`openresty.service`, `nginx.service`},
		Binaries: []string{
			`/usr/local/openresty/nginx/sbin/nginx`,
			`/usr/local/openresty/bin/openresty`,
			`/usr/local/openresty/nginx/sbin/openresty`,
			`/usr/bin/openresty`,
		},
		VersionArgs: []string{`-v`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/usr/local/openresty/nginx/conf/nginx.conf`, Description: `OpenResty 主配置文件`},
		},
		SiteDirs: []string{
			`/usr/local/openresty/nginx/conf/conf.d`,
			`/etc/nginx/conf.d`,
		},
		ImageHints: []string{`openresty`},
	},
	{
		Name:        `caddy`,
		DisplayName: `Caddy`,
		Description: `自动 HTTPS 的现代 Web 服务器 / 反向代理`,
		Units:       []string{`caddy.service`},
		Binaries:    []string{`/usr/bin/caddy`, `/usr/local/bin/caddy`},
		VersionArgs: []string{`version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/caddy/Caddyfile`, Description: `Caddyfile 站点配置文件`},
		},
		// caddy 的站点片段与主 Caddyfile 同目录（主配置 import *.caddyfile），
		// 因此站点目录即配置目录本身。列在 SiteDirs 后，除托管站点扫描外，
		// 也让容器形态的站点配置目录探测 / 主配置读取白名单覆盖该目录。
		SiteDirs:   []string{`/etc/caddy`},
		ImageHints: []string{`caddy`},
	},

	// ---- 数据库服务（宿主机直接安装的纳管探测 + 服务生命周期管理）----
	{
		Name:        `mysql`,
		DisplayName: `MySQL`,
		Description: `流行的开源关系型数据库（宿主机安装）`,
		Units:       []string{`mysql.service`, `mysqld.service`},
		Binaries:    []string{`/usr/sbin/mysqld`, `/usr/sbin/mariadbd`, `/usr/local/mysql/bin/mysqld`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/mysql/my.cnf`, Description: `MySQL 主配置文件（Debian 系入口）`},
			{Path: `/etc/my.cnf`, Description: `MySQL 主配置文件（RHEL 系）`},
		},
		ImageHints: []string{`mysql`},
		Ports:      []int{3306},
	},
	{
		Name:        `mariadb`,
		DisplayName: `MariaDB`,
		Description: `MySQL 社区分支（宿主机安装）`,
		Units:       []string{`mariadb.service`, `mariadbd.service`, `mysql.service`},
		Binaries:    []string{`/usr/sbin/mariadbd`, `/usr/sbin/mysqld`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/mysql/mariadb.cnf`, Description: `MariaDB 主配置文件（Debian 系入口）`},
			{Path: `/etc/mysql/my.cnf`, Description: `MySQL 系主配置文件`},
			{Path: `/etc/my.cnf`, Description: `MySQL 系主配置文件（RHEL 系）`},
		},
		ImageHints: []string{`mariadb`},
		Ports:      []int{3306},
	},
	{
		Name:        `postgresql`,
		DisplayName: `PostgreSQL`,
		Description: `高级开源关系型数据库（宿主机安装）`,
		Units:       []string{`postgresql.service`},
		Binaries: []string{
			`/usr/lib/postgresql/*/bin/postgres`,
			`/usr/pgsql-*/bin/postgres`,
			`/usr/local/pgsql/bin/postgres`,
		},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/postgresql/*/main/postgresql.conf`, Description: `PostgreSQL 主配置文件（Debian 系，按版本号通配）`},
			{Path: `/var/lib/pgsql/data/postgresql.conf`, Description: `PostgreSQL 主配置文件（RHEL 系）`},
		},
		ImageHints: []string{`postgres`},
		Ports:      []int{5432},
	},
	{
		Name:        `redis`,
		DisplayName: `Redis`,
		Description: `高性能内存键值数据库（宿主机安装）`,
		Units:       []string{`redis-server.service`, `redis.service`},
		Binaries:    []string{`/usr/bin/redis-server`, `/usr/local/bin/redis-server`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/redis/redis.conf`, Description: `Redis 主配置文件（Debian 系）`},
			{Path: `/etc/redis.conf`, Description: `Redis 主配置文件（RHEL 系）`},
		},
		ImageHints: []string{`redis`},
		Ports:      []int{6379},
	},
	{
		Name:        `valkey`,
		DisplayName: `Valkey`,
		Description: `Redis 开源分支（宿主机安装）`,
		Units:       []string{`valkey.service`, `valkey-server.service`},
		Binaries:    []string{`/usr/bin/valkey-server`, `/usr/local/bin/valkey-server`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/valkey/valkey.conf`, Description: `Valkey 主配置文件`},
			{Path: `/etc/redis/redis.conf`, Description: `Redis 兼容配置文件`},
		},
		ImageHints: []string{`valkey`},
		Ports:      []int{6379},
	},
	{
		Name:        `mongodb`,
		DisplayName: `MongoDB`,
		Description: `文档型 NoSQL 数据库（宿主机安装）`,
		Units:       []string{`mongod.service`},
		Binaries:    []string{`/usr/bin/mongod`, `/usr/local/bin/mongod`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/mongod.conf`, Description: `MongoDB 主配置文件`},
		},
		ImageHints: []string{`mongo`},
		Ports:      []int{27017},
	},
	{
		Name:        `fail2ban`,
		DisplayName: `Fail2ban`,
		Description: `入侵防御：扫描日志并封禁暴力破解 IP（宿主机安装）`,
		Units:       []string{`fail2ban.service`},
		Binaries:    []string{`/usr/bin/fail2ban-client`, `/usr/local/bin/fail2ban-client`},
		VersionArgs: []string{`--version`},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: `/etc/fail2ban/jail.local`, Description: `Fail2ban 本地配置（覆盖 jail.conf 默认值）`},
			{Path: `/etc/fail2ban/jail.conf`, Description: `Fail2ban 默认配置（只读参考）`},
		},
		SiteDirs:   []string{},
		ImageHints: []string{},
	},
}

// Catalog 返回服务清单（只读副本，防外部篡改）
func Catalog() []*servicemgrdata.Entry {
	out := make([]*servicemgrdata.Entry, len(catalog))
	copy(out, catalog)
	return out
}

// WebServerNames Web 服务器类服务名（站点落盘目标的探测清单）
func WebServerNames() []string { return []string{`nginx`, `openresty`, `caddy`} }

// databaseEntries 数据库类服务名（宿主机数据库纳管探测清单，与展示顺序一致）
var databaseEntries = []string{`mysql`, `mariadb`, `postgresql`, `redis`, `valkey`, `mongodb`}

// DatabaseEntries 返回数据库类服务名清单
func DatabaseEntries() []string {
	out := make([]string, len(databaseEntries))
	copy(out, databaseEntries)
	return out
}

// IsDatabaseEntry 服务名是否为数据库类条目
func IsDatabaseEntry(name string) bool {
	for _, n := range databaseEntries {
		if strings.Compare(n, name) == 0 {
			return true
		}
	}
	return false
}

// findEntry 按名称查找清单条目
func findEntry(name string) *servicemgrdata.Entry {
	for _, e := range catalog {
		if strings.Compare(e.Name, name) == 0 {
			return e
		}
	}
	return nil
}

// unitCandidates 生成候选 unit 文件路径（目标环境视角）
func unitCandidates(units []string) []string {
	dirs := []string{
		`/etc/systemd/system/`,
		`/usr/lib/systemd/system/`,
		`/lib/systemd/system/`,
	}
	out := make([]string, 0, len(units)*len(dirs))
	for _, u := range units {
		for _, d := range dirs {
			out = append(out, d+u)
		}
	}
	return out
}
