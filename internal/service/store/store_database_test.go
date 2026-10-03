package service

import (
	"strings"
	"testing"
)

// dbSpecTOML 声明了 [database] 的最小应用描述
const dbSpecTOML = `
schema = "gopanel.store/v1"
ident = "blog"
name = "Blog"
version = "1.0.0"
category = "工具"
compose = "services:\n  blog:\n    image: blog:latest\n    environment:\n      WORDPRESS_DB_HOST: \"${DB_HOST}\"\n      WORDPRESS_DB_NAME: \"${DB_NAME}\"\n"

[database]
types = ["mysql", "mariadb"]
name = "blog_db"
required = true
`

// optionalDbSpecTOML 可选关联的应用描述（如自带 SQLite 内置存储）
const optionalDbSpecTOML = `
schema = "gopanel.store/v1"
ident = "dns"
name = "DNS"
version = "1.0.0"
category = "网络"
compose = "services:\n  dns:\n    image: dns:latest\n    environment:\n      DNS_DB_HOST: \"${DB_HOST}\"\n      DNS_DB_NAME: \"${DB_NAME}\"\n"

[database]
types = ["mysql", "mariadb"]
name = "dns_db"
`

// TestParseStoreAppDatabase 解析 [database] 声明：types / 默认库名
func TestParseStoreAppDatabase(t *testing.T) {
	spec, err := ParseStoreApp([]byte(dbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Databases) != 1 {
		t.Fatalf("应解析出 1 组 [database] 声明，实际 %d", len(spec.Databases))
	}
	if len(spec.Databases[0].Types) != 2 || spec.Databases[0].Types[0] != `mysql` || spec.Databases[0].Types[1] != `mariadb` {
		t.Errorf("types 应为 mysql+mariadb，实际 %v", spec.Databases[0].Types)
	}
	if spec.Databases[0].Name != `blog_db` {
		t.Errorf("默认库名应为 blog_db，实际 %q", spec.Databases[0].Name)
	}
}

// TestParseStoreAppDatabaseUser [database] user 默认用户名：解析、Redis 组忽略、非法拒绝
func TestParseStoreAppDatabaseUser(t *testing.T) {
	// 声明 user：SQL 组解析生效，默认用户名供安装表单预填与安装期采用
	spec, err := ParseStoreApp([]byte(dbSpecTOML + "user = \"blog_user\"\n"))
	if err != nil {
		t.Fatalf("声明默认用户名不应报错: %v", err)
	}
	if spec.Databases[0].User != `blog_user` {
		t.Fatalf("默认用户名应为 blog_user，实际 %q", spec.Databases[0].User)
	}
	if StoreDatabaseDefaultUser(spec.Databases[0]) != `blog_user` {
		t.Errorf("StoreDatabaseDefaultUser 应返回声明值 %q", StoreDatabaseDefaultUser(spec.Databases[0]))
	}
	// 未声明 user：返回空（前端/安装期随机生成）
	spec3, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "nouser"
compose = "services: {}\n"

[database]
types = ["mysql"]
`))
	if err != nil {
		t.Fatalf("未声明 user 不应报错: %v", err)
	}
	if spec3.Databases[0].User != `` {
		t.Fatalf("未声明 user 应为空，实际 %q", spec3.Databases[0].User)
	}
	// Redis/valkey 组没有账号概念：声明 user 被忽略（不校验、不保留）
	spec4, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "cache"
compose = "services: {}\n"

[database]
types = ["redis", "valkey"]
user = "not_used"
`))
	if err != nil {
		t.Fatalf("Redis 组声明 user 不应报错: %v", err)
	}
	if spec4.Databases[0].User != `` {
		t.Fatalf("Redis 组 user 应被忽略，实际 %q", spec4.Databases[0].User)
	}
	// 非法 user（含连字符 / 超长）：拒绝
	bad := []string{`blog-user`, `a-b`, `abcdefghijklmnopqrstuvwxyz1234567`}
	for _, u := range bad {
		if _, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "bad"
compose = "services: {}\n"

[database]
types = ["mysql"]
user = "` + u + `"
`)); err == nil {
			t.Errorf("非法默认用户名 %q 应被拒绝", u)
		}
	}
}

// TestParseStoreAppDatabaseDefaults 未声明 types/name 时的缺省行为
func TestParseStoreAppDatabaseDefaults(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "wiki"
compose = "services: {}\n"

[database]
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Databases) != 1 {
		t.Fatalf("应解析出 1 组 [database] 声明，实际 %d", len(spec.Databases))
	}
	if len(spec.Databases[0].Types) != 2 {
		t.Errorf("types 缺省应为 mysql+mariadb，实际 %v", spec.Databases[0].Types)
	}
	if spec.Databases[0].Name != `wiki` {
		t.Errorf("未声明 name 时应回退应用 ident，实际 %q", spec.Databases[0].Name)
	}
	if spec.Databases[0].Required {
		t.Error("未声明 required 时应缺省为可选关联（false）")
	}
	if StoreDatabaseDefaultName(spec, spec.Databases[0]) != `wiki` {
		t.Errorf("默认库名应回退到应用 ident，实际 %q", StoreDatabaseDefaultName(spec, spec.Databases[0]))
	}
}

// TestParseStoreAppDatabaseRequired required=true 表示必须关联
func TestParseStoreAppDatabaseRequired(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "wp"
compose = "services: {}\n"

[database]
required = true
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if !spec.Databases[0].Required {
		t.Error("required = true 应被解析")
	}
}

// TestParseStoreAppDatabaseSingleType 单值写法 type = "mariadb"
func TestParseStoreAppDatabaseSingleType(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
type = "MariaDB"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Databases[0].Types) != 1 || spec.Databases[0].Types[0] != `mariadb` {
		t.Errorf("type 单值写法应归一化为 mariadb，实际 %v", spec.Databases[0].Types)
	}
}

// TestParseStoreAppDatabaseInvalid 非法声明必须被拒绝
func TestParseStoreAppDatabaseInvalid(t *testing.T) {
	cases := map[string]string{
		`不支持类型`: `
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
types = ["mongodb"]
`,
		`非法库名`: `
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
name = "my-db.bad"
`,
	}
	for name, toml := range cases {
		if _, err := ParseStoreApp([]byte(toml)); err == nil {
			t.Errorf("%s：应解析报错", name)
		}
	}
}

// TestStoreTypeAllowed mariadb 与 mysql、valkey 与 redis 归同组兼容
func TestStoreTypeAllowed(t *testing.T) {
	if !storeTypeAllowed(`mariadb`, []string{`mysql`}) {
		t.Error("mariadb 实例应可关联声明 mysql 的应用")
	}
	if !storeTypeAllowed(`mysql`, []string{`mariadb`, `mysql`}) {
		t.Error("mysql 实例应可关联声明 mariadb 的应用")
	}
	if storeTypeAllowed(`postgresql`, []string{`mysql`, `mariadb`}) {
		t.Error("postgresql 实例不应命中 mysql 组")
	}
	if !storeTypeAllowed(`redis`, []string{`valkey`}) {
		t.Error("redis 实例应可关联声明 valkey 的应用（协议兼容同组）")
	}
	if !storeTypeAllowed(`redis`, []string{`redis`, `postgresql`}) {
		t.Error("redis 实例应可关联声明 redis 的应用")
	}
	if storeTypeAllowed(`mysql`, []string{`redis`, `valkey`}) {
		t.Error("mysql 实例不应命中 redis 组")
	}
}

// TestStoreDatabaseValuePatterns 库名 / 用户名 / 密码取值规则
func TestStoreDatabaseValuePatterns(t *testing.T) {
	if !storeDBNamePattern.MatchString(`blog_db_1`) || storeDBNamePattern.MatchString(`bad-name`) || storeDBNamePattern.MatchString(``) {
		t.Error("库名规则不符合预期")
	}
	if !storeDBUserPattern.MatchString(`blog_a1`) || storeDBUserPattern.MatchString(`bad name`) {
		t.Error("用户名规则不符合预期")
	}
	if !storeDBPasswordPattern.MatchString(`Abc12345`) || storeDBPasswordPattern.MatchString(`short1`) || storeDBPasswordPattern.MatchString(`含 ${} 特殊字符`) {
		t.Error("密码规则不符合预期（8-64 位字母数字）")
	}
}

// TestRandomStoreDBUser 随机用户名生成：前缀取 ident、后缀随机、命中取值规则
func TestRandomStoreDBUser(t *testing.T) {
	user, err := randomStoreDBUser(`WordPress-Super.Blog`)
	if err != nil {
		t.Fatalf("生成随机用户名失败: %v", err)
	}
	if !strings.HasPrefix(user, `wordpres`) || !storeDBUserPattern.MatchString(user) {
		t.Errorf("随机用户名格式不符合预期: %q", user)
	}
	// ident 全部为非法字符时回退 app 前缀
	user2, err := randomStoreDBUser(`中文!!`)
	if err != nil {
		t.Fatalf("生成随机用户名失败: %v", err)
	}
	if !strings.HasPrefix(user2, `app_`) || !storeDBUserPattern.MatchString(user2) {
		t.Errorf("非法 ident 应回退 app 前缀: %q", user2)
	}
	a, err := randomStoreSecret(16)
	if err != nil || len(a) != 16 {
		t.Fatalf("随机密码长度应为 16，实际 %q err=%v", a, err)
	}
	if a == mustRandom(t, 16) {
		t.Error("两次随机生成不应相同")
	}
}

// mustRandom 测试辅助：失败即终止
func mustRandom(t *testing.T, n int) string {
	t.Helper()
	value, err := randomStoreSecret(n)
	if err != nil {
		t.Fatalf("生成随机串失败: %v", err)
	}
	return value
}

// TestParseStoreAppDatabaseExtendedTypes 扩展类型：postgresql / redis / valkey 合法（声明值保留原文）
func TestParseStoreAppDatabaseExtendedTypes(t *testing.T) {
	for _, typ := range []string{`postgresql`, `redis`, `valkey`} {
		spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
types = ["` + typ + `"]
required = true
`))
		if err != nil {
			t.Fatalf("types=%s 应解析通过: %v", typ, err)
		}
		if len(spec.Databases[0].Types) != 1 || spec.Databases[0].Types[0] != typ {
			t.Errorf("types=%s 应原样保留，实际 %v", typ, spec.Databases[0].Types)
		}
	}
}

// TestBuildStoreDatabaseVarsSkipsEmptySlots 值为空的槽位不注入：
// Redis/valkey 关联没有库与账号概念，name / user（及免密实例的 password）为空
func TestBuildStoreDatabaseVarsSkipsEmptySlots(t *testing.T) {
	vars := buildStoreDatabaseVars(nil, map[string]string{
		`host`: `127.0.0.1`, `port`: `6379`, `name`: ``, `user`: ``, `password`: ``,
	})
	if len(vars) != 2 || vars[`DB_HOST`] != `127.0.0.1` || vars[`DB_PORT`] != `6379` {
		t.Errorf("空值槽位不应注入变量，实际 %v", vars)
	}
	// SQL 类库五槽均有值，全部注入
	full := buildStoreDatabaseVars(nil, map[string]string{
		`host`: `127.0.0.1`, `port`: `3306`, `name`: `blog`, `user`: `blog_u`, `password`: `p1`,
	})
	if len(full) != 5 {
		t.Errorf("五槽有值时应全部注入，实际 %v", full)
	}
}

// TestParseStoreAppDatabaseNameFallback 连字符标识的库名回退：
// Redis 组不使用库名（ident 含连字符不应导致解析失败）；
// SQL 组未声明 name 时回退 ident 并把非法字符替换为下划线
func TestParseStoreAppDatabaseNameFallback(t *testing.T) {
	// 形态同 ipam-go：SQL 组有 name，Redis 组无 name，ident 含连字符
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "ipam-go"
compose = "services: {}\n"

[[databases]]
types = ["mysql", "mariadb"]
name = "ipam"
required = true

[[databases]]
types = ["redis", "valkey"]
required = false

[databases.env]
host = "CACHE_HOST"
port = "CACHE_PORT"
password = "CACHE_PASSWORD"
`))
	if err != nil {
		t.Fatalf("Redis 组不应因 ident 连字符解析失败: %v", err)
	}
	if spec.Databases[1].Name != `` {
		t.Errorf("Redis 组库名应为空（不使用），实际 %q", spec.Databases[1].Name)
	}
	// SQL 组未声明 name：回退 ident 并合法化（连字符 → 下划线）
	spec2, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "my-app"

[database]
types = ["postgresql"]
required = true
`))
	if err != nil {
		t.Fatalf("SQL 组库名回退应解析通过: %v", err)
	}
	if spec2.Databases[0].Name != `my_app` {
		t.Errorf("SQL 组库名应合法化为 my_app，实际 %q", spec2.Databases[0].Name)
	}
	// Redis-only 组显式声明非法 name 同样不校验（库名不参与 Redis 关联）
	if _, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"

[database]
types = ["redis"]
name = "bad-name!"
required = true
`)); err != nil {
		t.Fatalf("Redis 组显式 name 不应校验: %v", err)
	}
}
