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
	if spec.Database == nil {
		t.Fatal("应解析出 [database] 声明")
	}
	if len(spec.Database.Types) != 2 || spec.Database.Types[0] != `mysql` || spec.Database.Types[1] != `mariadb` {
		t.Errorf("types 应为 mysql+mariadb，实际 %v", spec.Database.Types)
	}
	if spec.Database.Name != `blog_db` {
		t.Errorf("默认库名应为 blog_db，实际 %q", spec.Database.Name)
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
	if spec.Database == nil {
		t.Fatal("应解析出 [database] 声明")
	}
	if len(spec.Database.Types) != 2 {
		t.Errorf("types 缺省应为 mysql+mariadb，实际 %v", spec.Database.Types)
	}
	if spec.Database.Name != `wiki` {
		t.Errorf("未声明 name 时应回退应用 ident，实际 %q", spec.Database.Name)
	}
	if spec.Database.Required {
		t.Error("未声明 required 时应缺省为可选关联（false）")
	}
	if StoreDatabaseDefaultName(spec) != `wiki` {
		t.Errorf("默认库名应回退到应用 ident，实际 %q", StoreDatabaseDefaultName(spec))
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
	if !spec.Database.Required {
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
	if len(spec.Database.Types) != 1 || spec.Database.Types[0] != `mariadb` {
		t.Errorf("type 单值写法应归一化为 mariadb，实际 %v", spec.Database.Types)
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
types = ["postgresql"]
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

// TestStoreTypeAllowed mariadb 与 mysql 归同组兼容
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
