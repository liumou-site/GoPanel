// compose_task_pull.go 编排更新任务的镜像拉取与清单解析辅助（见 compose_task.go）：
// 通过 Docker Engine API 逐镜像 Pull 并输出逐层实时进度；镜像清单解析优先
// docker compose config --format json（含 .env 插值），失败回退 YAML 直析。
package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
	"gopkg.in/yaml.v3"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// pullImageWithProgress 通过 Docker Engine API 拉取镜像并把 jsonmessage 流
// 原样转成任务日志：带层 ID 的进度事件按层 ID 原地改写（ReplaceLog），
// 其余事件（Pulling from / Digest / Status / 报错）一律原文追加。
//
// 不做任何「结论式」改写：成功就是引擎说的话，失败就是引擎的报错原文
// （含 ErrorDetail 的 code / message）。谁都没有比引擎更真实的判断 —— 面板
// 在这里加一句「镜像已是最新」只会让真正的错误无从查起。
func pullImageWithProgress(ctx context.Context, cli *client.Client, image string, r *tasksvc.Runner) error {
	// 引擎请求也要留痕：镜像引用是用户可见的输入，出问题时第一个要核对的就是
	// 「到底拿什么引用去 pull 的」（是否被镜像站改写、tag / digest 有没有拼错）
	r.Command(`POST /images/create?fromImage=` + image + `（Docker Engine API 拉取镜像）`)
	resp, err := cli.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		r.Logf(`✖ 拉取请求 %s 未被引擎接受，原始错误：%v`, image, err)
		return err
	}
	defer func() { _ = resp.Close() }()
	for msg, err := range resp.JSONMessages(ctx) {
		if err != nil {
			r.Logf(`✖ 拉取 %s 的响应流中断，原始错误：%v`, image, err)
			return err
		}
		if msg.Error != nil {
			r.Logf(`✖ 引擎返回错误事件（原始响应）：%s`, formatPullError(msg))
			return fmt.Errorf(`%s`, formatPullError(msg))
		}
		if msg.ID != `` {
			if line, ok := formatPullLayerLine(msg); ok {
				r.ReplaceLog(msg.ID, `%s`, line)
			}
			continue
		}
		switch {
		case msg.Status != ``:
			r.Logf(`%s`, msg.Status)
		case msg.Stream != ``:
			r.Logf(`%s`, strings.TrimRight(msg.Stream, "\n"))
		}
	}
	return nil
}

// formatPullError 渲染引擎的错误事件：message 原文 + detail 的 code / message。
// 不附加任何解释，便于用户直接把这段话拿去搜索或贴给运维。
func formatPullError(msg jsonstream.Message) string {
	if msg.Error == nil {
		return `<空错误事件>`
	}
	line := msg.Error.Message
	parts := make([]string, 0, 2)
	if msg.Error.Code != 0 {
		parts = append(parts, fmt.Sprintf(`code=%d`, msg.Error.Code))
	}
	if msg.Error.Message != `` && msg.Error.Message != line {
		parts = append(parts, `message=`+msg.Error.Message)
	}
	if len(parts) > 0 {
		line += `（` + strings.Join(parts, `, `) + `）`
	}
	return line
}

// formatPullLayerLine 渲染单层进度行（同层事件反复覆盖同一行）：
// 「9ab86fe5e2e6 Downloading 45.2% (23.4MB/51.7MB)」
func formatPullLayerLine(msg jsonstream.Message) (string, bool) {
	if msg.Status == `` {
		return ``, false
	}
	line := msg.ID + ` ` + msg.Status
	if p := msg.Progress; p != nil && p.Total > 0 && !p.HideCounts {
		pct := float64(p.Current) / float64(p.Total) * 100
		line += fmt.Sprintf(` %5.1f%% (%s/%s)`, pct, formatBytes(p.Current), formatBytes(p.Total))
	}
	return line, true
}

// formatBytes 字节数人性化（12.3MB）
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%dB`, n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f%cB`, float64(n)/float64(div), "KMGTPE"[exp])
}

// imageExists 判断本地是否已有该镜像（拉取失败时决定能否沿用）
func imageExists(ctx context.Context, cli *client.Client, image string) (bool, error) {
	if _, err := cli.ImageInspect(ctx, image); err != nil {
		if errdefs.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// composeServiceImage 编排服务声明（仅解析镜像字段，JSON / YAML 双用）
type composeServiceImage struct {
	Image string `json:"image" yaml:"image"`
}

// composeConfigImages 执行 docker compose config --format json 提取镜像清单
// （服务级 .env 插值已由 compose 解析）。命令不可用或输出非 JSON 时报错，
// 由调用方回退 YAML 直析。
func composeConfigImages(configPath string) ([]string, error) {
	bin, prefix, err := newComposeRunner().resolveBinary()
	if err != nil {
		return nil, err
	}
	args := append(append([]string{}, prefix...),
		`-f`, configPath, `config`, `--format`, `json`)
	out, err := newComposeRunner().run(composeConfigTimeout, bin, args...)
	if err != nil {
		return nil, err
	}
	return composeJSONImages(out)
}

// composeJSONImages 从 docker compose config --format json 的输出提取镜像清单
func composeJSONImages(out string) ([]string, error) {
	var cfg struct {
		Services map[string]composeServiceImage `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		return nil, fmt.Errorf(`config 输出解析失败: %v`, err)
	}
	return collectComposeImages(cfg.Services), nil
}

// composeYAMLImages 回退：直接解析 YAML 文本中的 services[].image（不插值）
func composeYAMLImages(content string) ([]string, error) {
	var doc struct {
		Services map[string]composeServiceImage `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, err
	}
	return collectComposeImages(doc.Services), nil
}

// collectComposeImages 汇总镜像并去重；跳过空镜像与未解析的变量占位
// （${VAR} 未在 .env 定义时 compose 会置空或留原文）
func collectComposeImages(services map[string]composeServiceImage) []string {
	images := make([]string, 0, len(services))
	seen := map[string]bool{}
	for _, svc := range services {
		image := strings.TrimSpace(svc.Image)
		if image == `` || strings.Contains(image, `${`) || seen[image] {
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
		if line = strings.TrimRight(line, " \t"); line != `` {
			lines = append(lines, line)
		}
	}
	if len(lines) > 40 {
		lines = append([]string{fmt.Sprintf(`（前 %d 行已省略）`, len(lines)-40)}, lines[len(lines)-40:]...)
	}
	return lines
}
