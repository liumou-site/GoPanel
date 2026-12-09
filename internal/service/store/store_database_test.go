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
	if len(spec.Databases[0].Types) != 2 || strings.Compare(spec.Databases[0].Types[0], `mysql`) != 0 || strings.Compare(spec.Databases[0].Types[1], `mariadb`) != 0 {
		t.Errorf("types 应为 mysql+mariadb，实际 %v", spec.Databases[0].Types)
	}
	if strings.Compare(spec.Databases[0].Name, `blog_db`) != 0 {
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
	if strings.Compare(spec.Databases[0].User, `blog_user`) != 0 {
		t.Fatalf("默认用户名应为 blog_user，实际 %q", spec.Databases[0].User)
	}
	if strings.Compare(StoreDatabaseDefaultUser(spec.Databases[0]), `blog_user`) != 0 {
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
	if strings.Compare(spec3.Databases[0].User, ``) != 0 {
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
	if strings.Compare(spec4.Databases[0].User, ``) != 0 {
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
	if strings.Compare(spec.Databases[0].Name, `wiki`) != 0 {
		t.Errorf("未声明 name 时应回退应用 ident，实际 %q", spec.Databases[0].Name)
	}
	if spec.Databases[0].Required {
		t.Error("未声明 required 时应缺省为可选关联（false）")
	}
	if strings.Compare(StoreDatabaseDefaultName(spec, spec.Databases[0]), `wiki`) != 0 {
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
	if len(spec.Databases[0].Types) != 1 || strings.Compare(spec.Databases[0].Types[0], `mariadb`) != 0 {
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
