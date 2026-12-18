// compose_task_pull.go 编排更新任务的镜像拉取辅助（见 compose_task.go）：
// 通过 Docker Engine API 逐镜像 Pull 并输出逐层实时进度；失败降级
// （本地已有同名镜像则沿用）与清单解析见 compose_task_images.go。
package container

import (
	"context"
	"fmt"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
)

// pullProgress 拉取进度的落地面：*tasksvc.Runner 直接满足；并行多站竞速时
// 用带站点前缀的实现包一层，避免多路进度互相覆盖。
type pullProgress interface {
	Logf(format string, args ...any)
	ReplaceLog(marker, format string, args ...any)
	Command(command string)
}

// stepPercentReporter 可选进度落地面：支持细粒度进度的执行器
// （*tasksvc.Runner）实现该方法后，镜像拉取会按各层总字节数折算百分比，
// 避免整个拉取过程进度条一直停在步骤起点。
type stepPercentReporter interface {
	SetStepPercent(percent int)
}

// pullTarget 一次拉取的镜像引用与认证信息。
type pullTarget struct {
	image        string
	registryAuth string
}

// pullImageWithProgress 通过 Docker Engine API 拉取镜像并把 jsonmessage 流
// 原样转成任务日志；Kiri 兼容策略的重试包装见 kiri_pull_policy.go。
func pullImageWithProgress(ctx context.Context, cli *client.Client, target pullTarget, r pullProgress) error {
	return pullImageWithKiriPolicy(ctx, cli, target, r)
}

// pullImageOnce 执行一次拉取（不处理 Kiri 跳转重试）。
//
// 带层 ID 的进度事件按层 ID 原地改写（ReplaceLog），
// 其余事件（Pulling from / Digest / Status / 报错）一律原文追加。
//
// 不做任何「结论式」改写：成功就是引擎说的话，失败就是引擎的报错原文
// （含 ErrorDetail 的 code / message）。谁都没有比引擎更真实的判断 —— 面板
// 在这里加一句「镜像已是最新」只会让真正的错误无从查起。
func pullImageOnce(ctx context.Context, cli *client.Client, target pullTarget, r pullProgress) error {
	image := target.image
	registryAuth := target.registryAuth
	// 引擎请求也要留痕：镜像引用是用户可见的输入，出问题时第一个要核对的就是
	// 「到底拿什么引用去 pull 的」（是否被镜像站改写、tag / digest 有没有拼错）
	r.Command(`POST /images/create?fromImage=` + image + `（Docker Engine API 拉取镜像）`)
	resp, err := cli.ImagePull(ctx, image, client.ImagePullOptions{RegistryAuth: registryAuth})
	if err != nil {
		r.Logf(`✖ 拉取请求 %s 未被引擎接受，原始错误：%v`, image, err)
		return err
	}
	defer func() { _ = resp.Close() }()
	// 按层完成度折算整体百分比：每层等权，避免先完成的层在总大小尚未全部
	// 上报时把进度一下顶到 99%。状态事件（Download complete / Pull complete /
	// Already exists）把该层记为完成，单层下载中则用 current/total 比例。
	type layerProgress struct {
		current int64
		total   int64
		done    bool
	}
	layers := make(map[string]*layerProgress)
	reportProgress := func() {
		reporter, ok := r.(stepPercentReporter)
		if !ok || len(layers) == 0 {
			return
		}
		var sum float64
		for _, lp := range layers {
			switch {
			case lp.done:
				sum += 1
			case lp.total > 0:
				ratio := float64(lp.current) / float64(lp.total)
				if ratio > 1 {
					ratio = 1
				}
				sum += ratio
			}
		}
		percent := int(sum * 100 / float64(len(layers)))
		if percent >= 100 {
			percent = 99
		}
		if percent > 0 {
			reporter.SetStepPercent(percent)
		}
	}
	for msg, err := range resp.JSONMessages(ctx) {
		if err != nil {
			r.Logf(`✖ 拉取 %s 的响应流中断，原始错误：%v`, image, err)
			return err
		}
		if msg.Error != nil {
			r.Logf(`✖ 引擎返回错误事件（原始响应）：%s`, formatPullError(msg))
			return fmt.Errorf(`%s`, formatPullError(msg))
		}
		if strings.Compare(msg.ID, ``) != 0 {
			if line, ok := formatPullLayerLine(msg); ok {
				r.ReplaceLog(msg.ID, `%s`, line)
			}
			lp := layers[msg.ID]
			if lp == nil {
				lp = &layerProgress{}
				layers[msg.ID] = lp
			}
			switch {
			case strings.Contains(msg.Status, `complete`) || strings.Compare(msg.Status, `Already exists`) == 0:
				lp.done = true
			case msg.Progress != nil && msg.Progress.Total > 0:
				lp.current = msg.Progress.Current
				lp.total = msg.Progress.Total
			}
			reportProgress()
			continue
		}
		switch {
		case strings.Compare(msg.Status, ``) != 0:
			r.Logf(`%s`, msg.Status)
		case strings.Compare(msg.Stream, ``) != 0:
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
	if strings.Compare(msg.Error.Message, ``) != 0 && strings.Compare(msg.Error.Message, line) != 0 {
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
	if strings.Compare(msg.Status, ``) == 0 {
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
