package service

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// overrideSpecTOML 用于验证「第二步手工编辑编排文件」的最小应用描述
const overrideSpecTOML = `
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
version = "1.0.0"
category = "工具"
compose = "services:\n  demo:\n    image: demo:latest\n    ports:\n      - \"${port}:8080\"\n"

[[options]]
name = "port"
label = "端口"
type = "port"
default = "8080"
`

// TestBuildInstallPlanUsesUserCompose 第二步手工编辑的编排文件应优先生效
func TestBuildInstallPlanUsesUserCompose(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: overrideSpecTOML}
	edited := "services:\n  demo:\n    image: demo:custom\n"
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident:           `demo`,
		Values:          map[string]string{`port`: `9090`},
		ComposeOverride: edited,
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if strings.Compare(plan.Compose, edited) != 0 {
		t.Fatalf("计划未采用用户编辑的编排文件:\n%s", plan.Compose)
	}
	if !plan.Edited {
		t.Fatalf("手工编辑后 edited 应为 true")
	}
}

// TestBuildInstallPlanRendersWhenNoOverride 未编辑时编排保留模板 ${VAR} 占位
// （不内联实际值，取值在 .env；compose 启动时读取 .env 插值）
func TestBuildInstallPlanRendersWhenNoOverride(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: overrideSpecTOML}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident:  `demo`,
		Values: map[string]string{`port`: `9090`},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if !bytes.Contains([]byte(plan.Compose), []byte(`${port}`)) {
		t.Fatalf("编排文件应保留 ${port} 变量占位（实际值在 .env），实际 %q", plan.Compose)
	}
	if bytes.Contains([]byte(plan.Compose), []byte(`9090`)) {
		t.Fatalf("编排文件不应内联实际值 9090，实际 %q", plan.Compose)
	}
	if !strings.Contains(plan.EnvContent, `port=9090`) {
		t.Fatalf("实际值应写入 .env 预览，实际 %s", plan.EnvContent)
	}
	if plan.Edited {
		t.Fatalf("未编辑时 edited 应为 false")
	}
}

// TestBuildInstallPlanEnvContent 统一规范：.env 明文内容随计划返回，含已有条目
func TestBuildInstallPlanEnvContent(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: overrideSpecTOML}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident:  `demo`,
		Values: map[string]string{`port`: `9090`},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if !strings.HasSuffix(plan.EnvFile, envfile.FileName) {
		t.Fatalf(".env 应落在应用根目录，实际 %s", plan.EnvFile)
	}
	if strings.Compare(plan.EnvContent, ``) == 0 {
		t.Fatal("计划应返回 .env 明文预览内容")
	}
	for _, want := range []string{`port=9090`, `STORE_APP_IDENT=demo`} {
		if !strings.Contains(plan.EnvContent, want) {
			t.Errorf(`预览缺少 %q：
%s`, want, plan.EnvContent)
		}
	}
	if strings.Compare(plan.ExampleFile, filepath.Join(filepath.Dir(plan.EnvFile), envfile.ExampleFileName)) != 0 {
		t.Errorf(`脱敏模板应与 .env 同目录，实际 %s`, plan.ExampleFile)
	}
}

// TestWritePlanFilesKeepsCustomEnv 已存在的自定义键与注释在安装时必须保留
func TestWritePlanFilesKeepsCustomEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, envfile.FileName)
	existing := "# 手工添加的变量\nEXTRA=keep\nPORT=1111\n"
	if err := os.WriteFile(envPath, []byte(existing), 0o600); err != nil {
		t.Fatalf("预置 .env 失败: %v", err)
	}
	plan := &StoreInstallPlan{
		Compose:     "services: {}\n",
		EnvFile:     envPath,
		ExampleFile: filepath.Join(dir, envfile.ExampleFileName),
		Vars:        map[string]string{`PORT`: `9090`, `NEW_KEY`: `v`},
	}
	if err := (&StoreService{}).writePlanFiles(plan, dir); err != nil {
		t.Fatalf("落盘失败: %v", err)
	}
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("读取 .env 失败: %v", err)
	}
	content := string(data)
	for _, want := range []string{`# 手工添加的变量`, `EXTRA=keep`, `PORT=9090`, `NEW_KEY=v`} {
		if !strings.Contains(content, want) {
			t.Errorf(`合并后缺少 %q：
%s`, want, content)
		}
	}
	if strings.Count(content, `PORT=`) != 1 {
		t.Errorf(`同名键应只出现一次：
%s`, content)
	}
	if len(plan.EnvWritten) != 2 {
		t.Errorf(`本次写入键应为 2 个（PORT/NEW_KEY），实际 %v`, plan.EnvWritten)
	}
	if _, err := os.Stat(plan.ExampleFile); err != nil {
		t.Errorf("应生成 .env.example: %v", err)
	}
	// 编排文件也应落盘
	if _, err := os.Stat(filepath.Join(dir, `compose.yaml`)); err != nil {
		t.Errorf("应生成 compose.yaml: %v", err)
	}
}

// TestBuildInstallPlanWarnsCustomEnv 目录里已有自定义变量时给出「只覆盖同名键」提示
func TestBuildInstallPlanWarnsCustomEnv(t *testing.T) {
	// 安装计划不校验版本来源：桩掉平台取数，避免触发真实镜像仓库请求
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: overrideSpecTOML}
	dir := filepath.Join(`data`, `store`, `local`, `demo`)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建应用目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(`data`, `store`, `local`)) })
	if err := os.WriteFile(filepath.Join(dir, envfile.FileName), []byte("MY_EXTRA=1\nport=8080\n"), 0o600); err != nil {
		t.Fatalf("预置 .env 失败: %v", err)
	}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident:  `demo`,
		Values: map[string]string{`port`: `9090`},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	warned := false
	for _, item := range plan.Warnings {
		if strings.Contains(item, `MY_EXTRA`) && strings.Contains(item, `只覆盖同名键`) {
			warned = true
		}
	}
	if !warned {
		t.Errorf("应提示已有自定义变量，实际 %v", plan.Warnings)
	}
	if !strings.Contains(plan.EnvContent, `MY_EXTRA=1`) || !strings.Contains(plan.EnvContent, `port=9090`) {
		t.Errorf(".env 预览应保留自定义键并覆盖同名键：\n%s", plan.EnvContent)
	}
}
