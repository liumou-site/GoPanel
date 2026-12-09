// compose_task_images.go 编排镜像清单解析（compose 更新任务与安装预拉取共用）：
// 优先 docker compose config --format json（含 .env 插值）；失败回退
// 「YAML 直析 + 同目录 .env 按 compose 语义插值」——商店应用的编排模板按
// 规范保留 ${VAR} 占位（实际取值在 .env），不插值会把占位当字面量跳过，
// 造成「强制更新镜像」静默不拉取（2026-11-06 现场：GoSpeedTest）。
package container

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// composeServiceImage 编排服务声明（仅解析镜像字段，JSON / YAML 双用）
type composeServiceImage struct {
	Image string `json:"image" yaml:"image"`
}

// composeConfigImages 执行 docker compose config --format json 提取镜像清单
// （服务级 .env 插值已由 compose 解析）。--project-directory 钉到编排文件
// 所在目录：.env 按规范与 compose.yaml 同目录，不依赖面板进程的当前工作目录。
// 命令不可用或输出非 JSON 时报错，由调用方回退 YAML 直析。
func composeConfigImages(configPath string, target EngineTarget) ([]string, error) {
	runner := newComposeRunnerAt(target)
	argv := &RunArgv{sub: []string{
		`-f`, configPath,
		`--project-directory`, filepath.Dir(configPath),
		`config`, `--format`, `json`,
	}}
	bin, args, err := runner.build(argv.sub)
	if err != nil {
		return nil, err
	}
	out, err := runner.run(composeConfigTimeout, bin, args...)
	if err != nil {
		return nil, err
	}
	return composeJSONImages(out)
}

// composeJSONImages 从 docker compose config --format json 的输出提取镜像清单。
//
// ⚠️ 执行器返回的是**合并输出**（stdout + stderr，见 gcsexec.Result）：compose
// 对未定义变量的插值告警（`time="..." level=warning msg="The \"ICP_RECORD\"
// variable is not set."`）走 stderr，会混在 JSON 前面 —— 直接 Unmarshal 的
// 现场就是 `invalid character 'i' in literal true (expecting 'r')`（解析器把
// `time=` 的 `t` 当成了 `true` 的开头）。这里先定位 JSON 起点，再用 Decoder
// 只取第一个 JSON 值（容忍其后残余输出）。
func composeJSONImages(out string) ([]string, error) {
	var cfg struct {
		Services map[string]composeServiceImage `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		// 合并输出被告警污染：跳到 JSON 对象起点重试
		start := strings.IndexByte(out, '{')
		if start < 0 {
			return nil, fmt.Errorf(`config 输出解析失败: %v`, err)
		}
		if err := json.NewDecoder(strings.NewReader(out[start:])).Decode(&cfg); err != nil {
			return nil, fmt.Errorf(`config 输出解析失败: %v`, err)
		}
	}
	return collectComposeImages(cfg.Services), nil
}

// loadEnvFile 解析 .env 文件（KEY=VAL 逐行；容忍 `export ` 前缀、行内注释与
// 成对单/双引号包裹的值）。文件不存在视为空表（镜像名全是字面量的编排无 .env）。
func loadEnvFile(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- path 固定为应用工作目录下的 .env
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	env := make(map[string]string)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), `export `))
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		key, value, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		// 成对引号包裹的值去掉引号（.env 惯例；不做 $ 展开与转义还原 ——
		// 镜像引用不需要那层语义）
		if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
		if strings.Compare(key, ``) != 0 {
			env[key] = value
		}
	}
	return env, nil
}

// interpolateComposeVars 按 compose 的插值语义替换编排文本中的变量引用：
//
//	${VAR}      → 环境值（未定义记入 unresolved，原文保留）
//	${VAR:-def} → 环境值非空取之，否则 def（定义但为空也取 def）
//	${VAR-def}  → 环境已定义取之（可为空），未定义取 def
//	$VAR        → 环境值（未定义记入 unresolved，原文保留）
//	$$          → 字面量 $
//
// 返回插值后的文本与「未解析的变量名去重清单」（仅供提示，不阻断）。
// 未解析时保留**完整原始引用**（含 ${} / $ 前缀）：原文不是可用镜像，
// 保留占位形态才能被镜像提取的占位过滤识别并快速失败。
func interpolateComposeVars(text string, env map[string]string) (string, []string) {
	if !strings.Contains(text, `$`) {
		return text, nil
	}
	seen := map[string]bool{}
	unresolved := make([]string, 0, 2)
	keepUnresolved := func(name, original string) string {
		if !seen[name] {
			seen[name] = true
			unresolved = append(unresolved, name)
		}
		return original
	}
	render := func(full, inner string) string {
		// inner 为 ${...} 内部或 $ 后的变量段；full 为文本中的完整原始引用
		name, def := inner, ``
		colonForm := false // ${VAR:-def}（定义但为空也取默认）
		if idx := strings.Index(inner, `:-`); idx >= 0 {
			name, colonForm, def = inner[:idx], true, inner[idx+2:]
		} else if idx := strings.IndexByte(inner, '-'); idx >= 0 {
			name, def = inner[:idx], inner[idx+1:]
		}
		value, ok := env[name]
		switch {
		case ok && strings.Compare(value, ``) != 0:
			return value
		case colonForm:
			return def
		case ok:
			return value // ${VAR-def} / ${VAR}：已定义（可为空）
		case strings.Compare(def, ``) != 0 || strings.Contains(inner, `-`):
			return def // ${VAR-def}：未定义取默认
		default:
			return keepUnresolved(name, full)
		}
	}
	var sb strings.Builder
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch != '$' || i == len(text)-1 {
			sb.WriteByte(ch)
			continue
		}
		next := text[i+1]
		switch next {
		case '$': // $$ → 字面量 $
			sb.WriteByte('$')
			i++
		case '{': // ${...}
			end := strings.IndexByte(text[i+2:], '}')
			if end < 0 { // 未闭合，按字面量输出
				sb.WriteByte(ch)
				continue
			}
			sb.WriteString(render(text[i:i+2+end+1], text[i+2:i+2+end]))
			i += 2 + end
		default: // $VAR（变量名到非字母数字下划线为止）
			j := i + 1
			for j < len(text) && (text[j] == '_' ||
				text[j] >= 'a' && text[j] <= 'z' ||
				text[j] >= 'A' && text[j] <= 'Z' ||
				text[j] >= '0' && text[j] <= '9') {
				j++
			}
			if j == i+1 { // 孤立 $，按字面量输出
				sb.WriteByte(ch)
				continue
			}
			sb.WriteString(render(text[i:j], text[i+1:j]))
			i = j - 1
		}
	}
	return sb.String(), unresolved
}

// composeYAMLImagesWithEnv 回退解析（带 .env 插值）：先把 .env 的值按 compose
// 语义插进编排文本，再提取 services[].image。返回镜像清单与「未解析占位」清单 ——
// 未解析的引用不参与拉取（原文占位不是可用镜像），由调用方决定提示或阻断。
func composeYAMLImagesWithEnv(content string, env map[string]string) ([]string, []string, error) {
	rendered, unresolved := interpolateComposeVars(content, env)
	var doc struct {
		Services map[string]composeServiceImage `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(rendered), &doc); err != nil {
		return nil, unresolved, err
	}
	return collectComposeImages(doc.Services), unresolved, nil
}

// collectComposeImages 汇总镜像并去重；跳过空镜像与未解析的变量占位
// （${VAR} 未在 .env 定义时 compose 会置空或留原文）
func collectComposeImages(services map[string]composeServiceImage) []string {
	images := make([]string, 0, len(services))
	seen := map[string]bool{}
	for _, svc := range services {
		image := strings.TrimSpace(svc.Image)
		if strings.Compare(image, ``) == 0 || strings.Contains(image, `${`) || seen[image] {
			continue
		}
		seen[image] = true
		images = append(images, image)
	}
	return images
}

// splitLogLines 把命令输出按行拆开（去空行，最多保留 40 行防刷屏）
func splitLogLines(out string) []string {
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if line = strings.TrimRight(line, " \t"); strings.Compare(line, ``) != 0 {
			lines = append(lines, line)
		}
	}
	if len(lines) > 40 {
		lines = append([]string{fmt.Sprintf(`（前 %d 行已省略）`, len(lines)-40)}, lines[len(lines)-40:]...)
	}
	return lines
}
