//go:build storeverify

// 商店应用启动验证 harness（go test -tags storeverify）：
// 复用面板安装链路（ParseStoreApp → 变量合并 → 渠道镜像 → 数据库注入 →
// 模板渲染 → 挂载目录准备 → host-gateway 映射），把每个应用的 compose.yaml
// 与 .env 渲染落盘到指定目录，供驱动脚本执行 docker compose 启动验证。
// 与面板真实安装的唯一差异是不执行 docker compose（由驱动脚本执行）。
package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/service/envfile"
)

// verifyValues 输入取值：global 全局覆盖，apps 按应用覆盖安装参数，
// dbs 按应用给出数据库注入变量（模拟面板数据库关联注入的 vars）。
type verifyValues struct {
	Global map[string]string            `json:"global"`
	Apps   map[string]map[string]string `json:"apps"`
	DBs    map[string]map[string]string `json:"dbs"`
}

// verifyResult 单个应用的渲染结果摘要（写给驱动脚本）
type verifyResult struct {
	Ident      string   `json:"ident"`
	OK         bool     `json:"ok"`
	Error      string   `json:"error,omitempty"`
	WorkDir    string   `json:"work_dir,omitempty"`
	Images     []string `json:"images,omitempty"`
	Unresolved []string `json:"unresolved,omitempty"` // 渲染后仍残留的 ${VAR}（模板变量拼写错误信号）
	Warnings   []string `json:"warnings,omitempty"`
}

var verifyVarRe = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*\}`)
var verifyImageLineRe = regexp.MustCompile(`(?m)^\s*image:\s*(.+)$`)

func TestStoreVerifyRender(t *testing.T) {
	srcDir := os.Getenv(`STORE_VERIFY_SRC`)
	outRoot := os.Getenv(`STORE_VERIFY_OUT`)
	valuesPath := os.Getenv(`STORE_VERIFY_VALUES`)
	resultPath := os.Getenv(`STORE_VERIFY_RESULT`)
	if srcDir == `` || outRoot == `` {
		t.Fatalf(`缺少 STORE_VERIFY_SRC / STORE_VERIFY_OUT 环境变量`)
	}
	raw, err := os.ReadFile(valuesPath)
	if err != nil {
		t.Fatalf(`读取取值文件失败: %v`, err)
	}
	values := &verifyValues{}
	if err := json.Unmarshal(raw, values); err != nil {
		t.Fatalf(`解析取值文件失败: %v`, err)
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf(`读取应用描述目录失败: %v`, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), `.toml`) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	results := make([]*verifyResult, 0, len(names))
	for _, name := range names {
		results = append(results, renderOneForVerify(name, srcDir, outRoot, values))
	}
	out, _ := json.MarshalIndent(results, ``, `  `)
	if resultPath != `` {
		if err := os.WriteFile(resultPath, out, 0o644); err != nil {
			t.Fatalf(`写出结果失败: %v`, err)
		}
	}
	failed := 0
	for _, r := range results {
		if r.OK {
			t.Logf(`PASS %s`, r.Ident)
		} else {
			failed++
			t.Logf(`FAIL %s: %s`, r.Ident, r.Error)
		}
	}
	if failed > 0 {
		t.Fatalf(`%d 个应用渲染失败`, failed)
	}
}

// renderOneForVerify 单个应用的渲染落盘：等价于面板 buildInstallPlan 的变量与
// 文件准备阶段（不含 docker compose 执行与安装记录落库）。
func renderOneForVerify(name, srcDir, outRoot string, values *verifyValues) *verifyResult {
	res := &verifyResult{}
	data, err := os.ReadFile(filepath.Join(srcDir, name))
	if err != nil {
		res.Error = fmt.Sprintf(`读取描述失败: %v`, err)
		return res
	}
	spec, err := ParseStoreApp(data)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Ident = spec.Ident
	if err := CheckStoreArch(spec); err != nil {
		res.Error = err.Error()
		return res
	}
	if err := CheckStoreChannel(spec, ``); err != nil {
		res.Error = err.Error()
		return res
	}
	// 应用取值：声明默认值 + 全局覆盖 + 应用覆盖
	appValues := map[string]string{}
	for key, value := range values.Global {
		appValues[key] = value
	}
	for key, value := range values.Apps[spec.Ident] {
		appValues[key] = value
	}
	if err := CheckStoreRequired(spec, appValues, nil); err != nil {
		res.Error = err.Error()
		return res
	}
	vars, _ := BuildStoreVars(spec, appValues, nil)
	ApplyStoreChannelVars(spec, ``, vars)
	// 数据库注入变量（模拟面板关联本机实例后的注入）
	dbVars := values.DBs[spec.Ident]
	dbKeys := make([]string, 0, len(dbVars))
	for key := range dbVars {
		dbKeys = append(dbKeys, key)
	}
	sort.Strings(dbKeys)
	for _, key := range dbKeys {
		vars[key] = dbVars[key]
	}
	// 与面板一致：以「变量覆盖默认值」方式渲染（${VAR:-默认值}），
	// docker compose 启动时读取同目录 .env 完成插值，验证 .env 覆盖生效
	compose := RenderStoreTemplateWithDefaults(spec.Compose, vars)
	// 数据库注入后为编排文件补写 host-gateway 映射（面板行为：关联本机实例时）
	if len(dbVars) > 0 {
		mapped, mapErr := ensureStoreExtraHosts(compose)
		if mapErr != nil {
			res.Warnings = append(res.Warnings, `host-gateway 映射注入失败: `+mapErr.Error())
		} else {
			compose = mapped
		}
	}
	// 健康检查声明注入（面板行为：渲染后按服务写入 healthcheck 段）
	if len(spec.HealthChecks) > 0 {
		injected, hcWarnings, injectErr := injectStoreHealthChecks(compose, renderStoreHealthChecks(spec.HealthChecks, vars))
		res.Warnings = append(res.Warnings, hcWarnings...)
		if injectErr != nil {
			res.Warnings = append(res.Warnings, `健康检查注入失败: `+injectErr.Error())
		} else {
			compose = injected
		}
	}
	// 渲染完整性：残留 ${VAR} 说明模板引用了未声明变量（会渲染成空串埋雷）
	for _, m := range verifyVarRe.FindAllString(compose, -1) {
		res.Unresolved = append(res.Unresolved, m)
	}
	// 镜像清单（预拉取用）
	for _, m := range verifyImageLineRe.FindAllStringSubmatch(compose, -1) {
		res.Images = append(res.Images, strings.TrimSpace(m[1]))
	}
	// 落盘：compose.yaml + .env + 挂载目录
	workDir := filepath.Join(outRoot, spec.Ident)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		res.Error = fmt.Sprintf(`创建工作目录失败: %v`, err)
		return res
	}
	if err := os.WriteFile(filepath.Join(workDir, `compose.yaml`), []byte(compose), 0o644); err != nil {
		res.Error = fmt.Sprintf(`写出 compose.yaml 失败: %v`, err)
		return res
	}
	envPath := filepath.Join(workDir, envfile.FileName)
	envLines := make([]string, 0, len(vars))
	for _, item := range storeVariablesOf(vars) {
		envLines = append(envLines, item.Key+`=`+item.Value)
	}
	if err := os.WriteFile(envPath, []byte(strings.Join(envLines, "\n")+"\n"), 0o600); err != nil {
		res.Error = fmt.Sprintf(`写出 .env 失败: %v`, err)
		return res
	}
	// 挂载目录：与面板一致，声明了属主的目录创建并调整属主
	mounts, skipped := planStoreMounts(spec.Volumes, workDir)
	_, mountWarnings := prepareStoreMountDirs(mounts)
	res.Warnings = append(res.Warnings, skipped...)
	res.Warnings = append(res.Warnings, mountWarnings...)
	res.WorkDir = workDir
	res.OK = true
	return res
}
