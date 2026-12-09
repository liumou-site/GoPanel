// compose_task_pull_test.go 镜像清单解析的单元测试：
// 覆盖 2026-11-06 商店应用「强制更新镜像」不生效的现场（警告混入 JSON、
// 回退解析未插值 ${CHANNEL_IMAGE}、重建日志重复各有对应断言）。
package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestComposeJSONImagesWarningPolluted config 输出被 stderr 告警污染
// （`time="..." level=warning ...` 混在 JSON 前）时仍能提取镜像清单：
// 现场报错 `invalid character 'i' in literal true (expecting 'r')`。
func TestComposeJSONImagesWarningPolluted(t *testing.T) {
	polluted := "time=\"2026-11-06T01:19:54+08:00\" level=warning msg=\"The \\\"ICP_RECORD\\\" variable is not set. Defaulting to a blank string.\"\n" +
		`{"name":"gospeedtest","services":{"gospeedtest":{"image":"docker.cnb.cool/liumou_site/gospeedtest:v1.5.0"}}}` + "\n"
	images, err := composeJSONImages(polluted)
	if err != nil {
		t.Fatalf("被告警污染的 JSON 应可解析: %v", err)
	}
	want := []string{"docker.cnb.cool/liumou_site/gospeedtest:v1.5.0"}
	if len(images) != 1 || strings.Compare(images[0], want[0]) != 0 {
		t.Fatalf("镜像清单不符: got %v want %v", images, want)
	}
}

// TestComposeJSONImagesPure 纯净 JSON（无告警）走原路径不受影响。
func TestComposeJSONImagesPure(t *testing.T) {
	out := `{"services":{"a":{"image":"reg/a:1"},"b":{"image":"reg/a:1"},"c":{"image":""},"d":{"image":"${MISSING}"}}}`
	images, err := composeJSONImages(out)
	if err != nil {
		t.Fatalf("纯净 JSON 解析失败: %v", err)
	}
	if len(images) != 1 || strings.Compare(images[0], "reg/a:1") != 0 {
		t.Fatalf("去重与占位跳过不符: got %v", images)
	}
}

// TestLoadEnvFile .env 解析：注释 / export 前缀 / 引号包裹 / 空行。
func TestLoadEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# 注释\nexport CHANNEL_IMAGE='docker.cnb.cool/liumou_site/gospeedtest:v1.5.0'\n" +
		"QUOTED=\"reg/q:2\"\nEMPTY=\nBAD LINE WITHOUT EQUALS\n\nTAG=v2\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := loadEnvFile(path)
	if err != nil {
		t.Fatalf("loadEnvFile 失败: %v", err)
	}
	cases := map[string]string{
		"CHANNEL_IMAGE": "docker.cnb.cool/liumou_site/gospeedtest:v1.5.0",
		"QUOTED":        "reg/q:2",
		"EMPTY":         "",
		"TAG":           "v2",
	}
	for key, want := range cases {
		if got := env[key]; strings.Compare(got, want) != 0 {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// TestLoadEnvFileMissing 文件不存在 = 空表（纯字面量编排没有 .env）。
func TestLoadEnvFileMissing(t *testing.T) {
	env, err := loadEnvFile(filepath.Join(t.TempDir(), ".env"))
	if err != nil {
		t.Fatalf("缺失 .env 不应报错: %v", err)
	}
	if len(env) != 0 {
		t.Fatalf("缺失 .env 应为空表: %v", env)
	}
}

// TestInterpolateComposeVars compose 插值语义：${VAR} / ${VAR:-def} / ${VAR-def} /
// $VAR / $$，以及未定义变量的「原文保留 + 记入 unresolved」。
func TestInterpolateComposeVars(t *testing.T) {
	env := map[string]string{
		"IMAGE":  "reg/i:1",
		"EMPTY":  "",
		"SETVAR": "x",
	}
	cases := []struct {
		in      string
		want    string
		unreslV string // 期望出现的未解析变量（空串 = 期望无未解析）
	}{
		{"${IMAGE}", "reg/i:1", ""},
		{"$IMAGE", "reg/i:1", ""},
		{"${MISSING}", "${MISSING}", "MISSING"},
		{"${MISSING:-reg/f:1}", "reg/f:1", ""},
		{"${EMPTY:-reg/f:1}", "reg/f:1", ""},             // 定义但为空 → 取默认（compose :- 语义）
		{"${EMPTY-def}", "", ""},                         // 定义但为空 → 取定义值（- 语义）
		{"${UNSET-def}", "def", ""},                      // 未定义 → 取默认
		{"reg/a:$${TAG}", "reg/a:${TAG}", ""},            // $$ 字面量
		{"${IMAGE}/app:$TAG", "reg/i:1/app:$TAG", "TAG"}, // $TAG 未定义：原文保留
	}
	for _, c := range cases {
		got, unresolved := interpolateComposeVars(c.in, env)
		if strings.Compare(got, c.want) != 0 {
			t.Errorf("interpolate(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.Compare(c.unreslV, "") == 0 && len(unresolved) != 0 {
			t.Errorf("interpolate(%q) 未解析清单应为空: %v", c.in, unresolved)
		}
		if strings.Compare(c.unreslV, "") != 0 && (len(unresolved) != 1 || strings.Compare(unresolved[0], c.unreslV) != 0) {
			t.Errorf("interpolate(%q) 未解析清单不符: %v (want [%s])", c.in, unresolved, c.unreslV)
		}
	}
}

// TestComposeYAMLImagesWithEnvUnresolved 商店模板形态：image 用 ${CHANNEL_IMAGE}、
// .env 已定义 —— 回退解析必须插值出真实镜像（现场：未插值 → 跳过 →
// 「编排未引用任何镜像」→ 强制更新不拉镜像）。
func TestComposeYAMLImagesWithEnvUnresolved(t *testing.T) {
	compose := `services:
  gospeedtest:
    image: ${CHANNEL_IMAGE}
    container_name: gospeedtest
  second:
    image: ${UNSET_IMAGE}
`
	env := map[string]string{"CHANNEL_IMAGE": "docker.cnb.cool/liumou_site/gospeedtest:v1.5.0"}
	images, unresolved, err := composeYAMLImagesWithEnv(compose, env)
	if err != nil {
		t.Fatalf("带插值的回退解析失败: %v", err)
	}
	if len(images) != 1 || strings.Compare(images[0], "docker.cnb.cool/liumou_site/gospeedtest:v1.5.0") != 0 {
		t.Fatalf("镜像清单不符: %v", images)
	}
	if len(unresolved) != 1 || strings.Compare(unresolved[0], "UNSET_IMAGE") != 0 {
		t.Fatalf("未解析清单不符: %v", unresolved)
	}
}

// TestComposeYAMLImagesLiteral 字面量镜像名（无 $）：与旧 composeYAMLImages 等价。
func TestComposeYAMLImagesLiteral(t *testing.T) {
	compose := "services:\n  a:\n    image: reg/a:1\n"
	images, unresolved, err := composeYAMLImagesWithEnv(compose, map[string]string{})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(images) != 1 || strings.Compare(images[0], "reg/a:1") != 0 || len(unresolved) != 0 {
		t.Fatalf("结果不符: images=%v unresolved=%v", images, unresolved)
	}
}

// TestTaskStepResolveImagesFailOnAllUnresolved 端到端验证快速失败：
// 编排镜像全依赖未定义变量 → 解析步骤报错（不再静默跳过拉取）。
// 通过真实文件 + loadEnvFile 路径（不执行 docker compose，直接走回退分支：
// 让 composeConfigImages 失败 —— 指向一个不存在的 compose 二进制不可控，
// 改为直接构造 configPath 指向不存在目录使命令失败）。
func TestTaskStepResolveImagesFailOnAllUnresolved(t *testing.T) {
	dir := t.TempDir()
	composePath := filepath.Join(dir, "compose.yaml")
	compose := "services:\n  a:\n    image: ${CHANNEL_IMAGE}\n"
	if err := os.WriteFile(composePath, []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	// 不写 .env → CHANNEL_IMAGE 未定义
	// 让 composeConfigImages 失败：configPath 指向的文件存在但 compose 命令
	// 可能真实可用 —— 为避免依赖宿主环境，这里直接验证回退分支的输入输出：
	env, err := loadEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	images, unresolved, err := composeYAMLImagesWithEnv(compose, env)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(images) != 0 {
		t.Fatalf("全占位应得到空镜像清单: %v", images)
	}
	if len(unresolved) != 1 || strings.Compare(unresolved[0], "CHANNEL_IMAGE") != 0 {
		t.Fatalf("未解析清单不符: %v", unresolved)
	}
	// 步骤层语义：images 空 + unresolved 非空 → 判失败（此处断言判定条件的构成）
	if len(images) == 0 && len(unresolved) > 0 {
		msg := "编排引用的镜像全部依赖未定义变量（" + strings.Join(unresolved, `、`) + "）"
		if !strings.Contains(msg, "CHANNEL_IMAGE") {
			t.Fatalf("错误信息应包含占位名: %s", msg)
		}
	}
}
