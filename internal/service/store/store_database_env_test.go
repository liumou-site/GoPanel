package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// 数据库环境变量绑定 / 保留名冲突校验，以及安装计划中的数据库关联与 DB_* 变量注入。

// TestParseStoreAppDatabaseReservedOption 声明 [database] 后禁止定义 DB_* 同名参数
func TestParseStoreAppDatabaseReservedOption(t *testing.T) {
	_, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
name = "app1"

[[options]]
name = "DB_HOST"
label = "数据库地址"
`))
	if err == nil {
		t.Fatal("与内置 DB_* 变量同名的安装参数应被拒绝")
	}
	if !strings.Contains(err.Error(), `DB_HOST`) {
		t.Errorf("错误信息应指出冲突变量名，实际 %v", err)
	}
	// 未声明 [database] 时同名参数合法（不注入 DB_*）
	if _, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[[options]]
name = "DB_HOST"
label = "数据库地址"
`)); err != nil {
		t.Errorf("未声明 [database] 时不应拒绝 DB_HOST 参数: %v", err)
	}
}

// TestParseStoreAppDatabaseEnvBinding 绑定变量名解析：声明值生效、空槽位回退默认
func TestParseStoreAppDatabaseEnvBinding(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "ipam"
compose = "services: {}\n"

[database]
name = "ipam"

[database.env]
host = "IPAM_GO_DB_HOST"
name = "IPAM_GO_DB_NAM"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	names := storeDatabaseVarNames(spec.Databases[0])
	if strings.Compare(names[`name`], `IPAM_GO_DB_NAM`) != 0 || strings.Compare(names[`host`], `IPAM_GO_DB_HOST`) != 0 {
		t.Errorf("绑定的变量名应生效，实际 %v", names)
	}
	if strings.Compare(names[`user`], `DB_USER`) != 0 || strings.Compare(names[`password`], `DB_PASSWORD`) != 0 || strings.Compare(names[`port`], `DB_PORT`) != 0 {
		t.Errorf("未绑定的槽位应回退默认名，实际 %v", names)
	}
	// 变量绑定生成：绑定名 → 值
	vars := buildStoreDatabaseVars(spec.Databases[0], map[string]string{
		`host`: `127.0.0.1`, `port`: `3306`, `name`: `ipam`, `user`: `u1`, `password`: `p1`,
	})
	if strings.Compare(vars[`IPAM_GO_DB_NAM`], `ipam`) != 0 || strings.Compare(vars[`IPAM_GO_DB_HOST`], `127.0.0.1`) != 0 {
		t.Errorf("绑定变量名应绑定到对应值，实际 %v", vars)
	}
	if strings.Compare(vars[`DB_NAME`], ``) != 0 || strings.Compare(vars[`IPAM_GO_DB_USER`], ``) != 0 {
		t.Errorf("未绑定/未知变量不应出现，实际 %v", vars)
	}
}

// TestParseStoreAppDatabaseEnvInvalid 非法变量名绑定必须被拒绝
func TestParseStoreAppDatabaseEnvInvalid(t *testing.T) {
	cases := map[string]string{
		`非法标识符`: `
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database.env]
name = "IPAM-GO-DB-NAM"
`,
		`数字开头`: `
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database.env]
name = "1DB_NAME"
`,
		`同名绑定冲突`: `
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database.env]
name = "IPAM_GO_DB"
user = "IPAM_GO_DB"
`,
	}
	for name, toml := range cases {
		if _, err := ParseStoreApp([]byte(toml)); err == nil {
			t.Errorf("%s：应解析报错", name)
		}
	}
}

// TestParseStoreAppDatabaseEnvOptionConflict 安装参数与绑定的变量名同名应被拒绝
func TestParseStoreAppDatabaseEnvOptionConflict(t *testing.T) {
	_, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "ipam"
compose = "services: {}\n"

[database.env]
name = "IPAM_GO_DB_NAM"

[[options]]
name = "IPAM_GO_DB_NAM"
label = "数据库名"
`))
	if err == nil {
		t.Fatal("与绑定变量名同名的安装参数应被拒绝")
	}
	// 绑定之外的参数不冲突
	if _, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "ipam"
compose = "services: {}\n"

[database.env]
name = "IPAM_GO_DB_NAM"

[[options]]
name = "IPAM_GO_DB_HOST"
label = "数据库地址"
`)); err != nil {
		t.Errorf("未与注入变量同名的参数不应被拒绝: %v", err)
	}
}

// TestBuildInstallPlanRequiresDatabaseLink required=true 的应用必须选择关联实例
func TestBuildInstallPlanRequiresDatabaseLink(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `blog`, Name: `Blog`, RepoKey: `local`, Version: `1.0.0`, Spec: dbSpecTOML}
	_, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `blog`})
	if err == nil {
		t.Fatal("required=true 未选择数据库实例时应报错")
	}
	if !strings.Contains(err.Error(), `关联数据库`) {
		t.Errorf("错误信息应提示需要关联数据库，实际 %v", err)
	}
	// 未声明 [database] 的应用不受影响
	app2 := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: overrideSpecTOML}
	if _, err := (&StoreService{}).BuildInstallPlan(app2, &StoreApplyRequest{Ident: `demo`}); err != nil {
		t.Errorf("未声明 [database] 的应用不应被拦截: %v", err)
	}
}

// TestBuildInstallPlanOptionalDatabase 可选关联：不选实例时正常生成计划且不注入数据库变量
func TestBuildInstallPlanOptionalDatabase(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `dns`, Name: `DNS`, RepoKey: `local`, Version: `1.0.0`, Spec: optionalDbSpecTOML}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `dns`})
	if err != nil {
		t.Fatalf("可选关联未选实例时不应报错: %v", err)
	}
	if len(plan.Databases) != 0 {
		t.Errorf("未关联时计划不应带出数据库概要: %+v", plan.Databases)
	}
	if strings.Compare(plan.Vars[`DB_HOST`], ``) != 0 || strings.Compare(plan.Vars[`DB_NAME`], ``) != 0 {
		t.Errorf("未关联时不应注入 DB_* 变量: %v", plan.Vars)
	}
	// 模板中的 ${DB_HOST} 保留变量占位（不内联实际值）：未关联时 .env 无该键，
	// docker compose 插值为空串（应用据此回退内置存储；用户在 .env 补键即可注入外部库）
	if !strings.Contains(plan.Compose, `DNS_DB_HOST: "${DB_HOST}"`) {
		t.Errorf("未关联时模板应保留 ${DB_HOST} 占位:\n%s", plan.Compose)
	}
}

// TestResolveStoreDatabaseOptionalSkips 可选关联 + 未提交表单：返回空关联且不报错
func TestResolveStoreDatabaseOptionalSkips(t *testing.T) {
	spec, err := ParseStoreApp([]byte(optionalDbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	res, err := (&StoreService{}).resolveStoreDatabases(spec, nil)
	if err != nil || res != nil {
		t.Fatalf("可选关联未选实例应返回 (nil, nil)，实际 (%v, %v)", res, err)
	}
	// required=true + 未提交表单：报错（不触达数据库，可离线测试）
	reqSpec, err := ParseStoreApp([]byte(dbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if _, err := (&StoreService{}).resolveStoreDatabases(reqSpec, nil); err == nil {
		t.Fatal("required=true 未选实例应报错")
	}
}
