// image_sync_task.go 镜像跨引擎同步：源引擎 save → 目标引擎 load。
//
// 不经镜像仓库、不落盘：本地构建 / 离线导入的镜像同样能同步；一个任务可
// 同步多张镜像，每张一步，进度与引擎原始输出都写进任务日志。任一端失败
// 都会关闭 io.Pipe 的另一端，避免任务永久挂住。
package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// imageSyncMaxImages 单次任务最多同步的镜像数（防止一次点击拖垮任务中心）。
const imageSyncMaxImages = 20

// SyncImagesOptions 一次镜像同步的入参。
type SyncImagesOptions struct {
	Images       []string `json:"images"`        // 镜像引用或 ID（须有标签，见步骤校验）
	FromEndpoint string   `json:"from_endpoint"` // 源引擎端点
	ToEndpoint   string   `json:"to_endpoint"`   // 目标引擎端点
}

// imageSyncStep 单张镜像的同步步骤（任务内串行，闭包无竞态）。
type imageSyncStep struct {
	svc      *Service
	image    string
	from, to EngineTarget
	index    int
	total    int
}

// SyncImagesTask 创建跨引擎镜像同步任务并返回任务 ID。
// 源与目标必须是不同的 Docker 兼容引擎；同一组「源 → 目标 → 镜像」有任务在跑时防重入。
func (s *Service) SyncImagesTask(opts SyncImagesOptions) (string, error) {
	images, err := normalizeSyncImages(opts.Images)
	if err != nil {
		return ``, err
	}
	from, err := resolveEngineTarget(opts.FromEndpoint)
	if err != nil {
		return ``, err
	}
	to, err := resolveEngineTarget(opts.ToEndpoint)
	if err != nil {
		return ``, err
	}
	if !IsDockerCompatibleKind(from.Kind) || !IsDockerCompatibleKind(to.Kind) {
		return ``, fmt.Errorf(`镜像同步只支持 Docker / Kiri / Podman / nerdctl 引擎`)
	}
	if strings.Compare(from.Endpoint, to.Endpoint) == 0 {
		return ``, errors.New(`源引擎与目标引擎不能相同`)
	}
	steps := make([]tasksvc.Step, 0, len(images))
	for i, image := range images {
		p := &imageSyncStep{svc: s, image: image, from: from, to: to, index: i + 1, total: len(images)}
		steps = append(steps, tasksvc.Step{
			Name: fmt.Sprintf(`同步镜像（%d/%d）：%s`, p.index, p.total, p.image),
			Fn:   p.run,
		})
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImageSync,
		Name:         fmt.Sprintf(`同步镜像 [%d 个] → %s`, len(images), to.Label()),
		ResourceUuid: imageSyncResource(from.Endpoint, to.Endpoint, images),
		ForceStop:    true,
		OnFinish: func(*taskdata.Task) {
			Svc.InvalidateInfo()
		},
	}, steps...)
}

// normalizeSyncImages 去空白、去重并限制数量；空引用在任务外拦掉。
func normalizeSyncImages(images []string) ([]string, error) {
	out := make([]string, 0, len(images))
	seen := make(map[string]bool, len(images))
	for _, raw := range images {
		image := strings.TrimSpace(raw)
		if strings.Compare(image, ``) == 0 || strings.Contains(image, `://`) {
			return nil, berrors.New(berrors.CodeInvalidInput, `镜像引用不合法: `+raw)
		}
		if !seen[image] {
			seen[image] = true
			out = append(out, image)
		}
		if len(out) > imageSyncMaxImages {
			return nil, berrors.New(berrors.CodeInvalidInput, fmt.Sprintf(`单次最多同步 %d 个镜像`, imageSyncMaxImages))
		}
	}
	if len(out) == 0 {
		return nil, berrors.New(berrors.CodeInvalidInput, `请选择要同步的镜像`)
	}
	return out, nil
}

// imageSyncResource 防重入粒度：源 + 目标 + 本批镜像，不同目标互不阻塞。
func imageSyncResource(from, to string, images []string) string {
	sum := sha256.Sum256([]byte(from + "\x00" + to + "\x00" + strings.Join(images, "\x00")))
	return `img-sync-` + hex.EncodeToString(sum[:8])
}

// run 同步单张镜像：校验标签与目标状态后流式传输。
func (p *imageSyncStep) run(ctx context.Context, r *tasksvc.Runner) error {
	ctx, cancel := context.WithTimeout(ctx, imageExportTimeout)
	defer cancel()
	srcCli, err := p.from.client()
	if err != nil {
		return err
	}
	defer func() { _ = srcCli.Close() }()
	dstCli, err := p.to.client()
	if err != nil {
		return err
	}
	defer func() { _ = dstCli.Close() }()

	r.Logf(`同步 %s：源 %s（%s）→ 目标 %s（%s）`,
		p.image, p.from.Label(), p.from.Endpoint, p.to.Label(), p.to.Endpoint)
	inspect, err := srcCli.ImageInspect(ctx, p.image)
	if err != nil {
		return berrors.Wrap(berrors.CodeDockerImageNotFound,
			fmt.Sprintf(`源引擎找不到镜像 %s，引擎原始响应：%v`, p.image, err), err)
	}
	refs := inspect.RepoTags
	if len(refs) == 0 {
		return berrors.New(berrors.CodeInvalidInput, fmt.Sprintf(`镜像 %s 无标签，无法同步；无标签镜像不支持同步`, p.image))
	}
	allSame, err := p.checkTarget(imageSyncCheckParams{
		ctx: ctx, cli: dstCli, refs: refs, sourceID: inspect.ID, progress: r,
	})
	if err != nil {
		return err
	}
	if allSame {
		r.SetResult(`%s 在目标引擎已存在同一镜像，跳过`, p.image)
		return nil
	}
	if err := syncImageArchive(imageSyncArchiveParams{
		ctx: ctx, src: srcCli, dst: dstCli, refs: refs, progress: r,
	}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf(`同步镜像 %s 失败：%v`, p.image, err)
	}
	r.SetResult(`已同步镜像 %s 到 %s`, p.image, p.to.Label())
	return nil
}

// imageSyncCheckParams 目标状态检查的入参。
type imageSyncCheckParams struct {
	ctx      context.Context
	cli      *client.Client
	refs     []string
	sourceID string
	progress imageSyncProgress
}

// checkTarget 检查目标同名引用：同 ID 跳过，不同 ID 提示覆盖。
func (p *imageSyncStep) checkTarget(in imageSyncCheckParams) (bool, error) {
	allSame := true
	for _, ref := range in.refs {
		exists, err := imageExists(in.ctx, in.cli, ref)
		if err != nil {
			return false, err
		}
		if !exists {
			allSame = false
			continue
		}
		current, err := in.cli.ImageInspect(in.ctx, ref)
		if err != nil {
			return false, err
		}
		if strings.Compare(current.ID, in.sourceID) == 0 {
			in.progress.Logf(`目标已有同一镜像 %s（%s），将跳过传输`, ref, shortImageID(in.sourceID))
			continue
		}
		allSame = false
		in.progress.Logf(`⚠ 目标已有同名 tag %s，加载后该 tag 将指向新镜像，旧镜像可能变为悬空`, ref)
	}
	return allSame, nil
}

// imageSyncProgress 同步过程需要的任务日志能力（便于单测替换）。
type imageSyncProgress interface {
	Logf(format string, args ...any)
	ReplaceLog(marker, format string, args ...any)
	Command(command string)
}

// imageSyncArchiveParams 跨引擎流式传输的入参。
type imageSyncArchiveParams struct {
	ctx      context.Context
	src      *client.Client
	dst      *client.Client
	refs     []string
	progress imageSyncProgress
}

// syncImageArchive 把源引擎的 tar 流直接喂给目标引擎的 ImageLoad。
func syncImageArchive(in imageSyncArchiveParams) error {
	reader, err := in.src.ImageSave(in.ctx, in.refs)
	if err != nil {
		return fmt.Errorf(`源引擎导出镜像失败：%v`, err)
	}
	defer func() { _ = reader.Close() }()
	in.progress.Command(`GET /images/get?names=` + strings.Join(in.refs, `,`) + `（源引擎导出）`)
	in.progress.Command(`POST /images/load?quiet=0（目标引擎加载）`)

	pr, pw := io.Pipe()
	copyErr := make(chan error, 1)
	go func() {
		_, cerr := copySyncStream(in.ctx, reader, pw, in.progress)
		_ = pw.CloseWithError(cerr)
		copyErr <- cerr
	}()
	res, err := in.dst.ImageLoad(in.ctx, pr, client.ImageLoadWithQuiet(false))
	if err != nil {
		_ = pr.CloseWithError(err)
		_ = <-copyErr // 等源端 goroutine 退出，避免任务结束后残留协程
		return fmt.Errorf(`目标引擎加载镜像失败：%v`, err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(res, 1<<20))
	closeErr := res.Close()
	if readErr != nil {
		_ = pr.CloseWithError(readErr)
		_ = <-copyErr
		return readErr
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if text := strings.TrimSpace(line); strings.Compare(text, ``) != 0 {
			in.progress.Logf(`%s`, text)
		}
	}
	if cerr := <-copyErr; cerr != nil {
		return cerr
	}
	return closeErr
}

// copySyncStream 边读边写并用 ReplaceLog 节流报告传输量。
func copySyncStream(ctx context.Context, src io.Reader, dst io.Writer, r imageSyncProgress) (int64, error) {
	buf := make([]byte, 1<<20)
	var total int64
	lastLog := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return total, fmt.Errorf(`写入目标引擎失败：%v`, err)
			}
			total += int64(n)
			if time.Since(lastLog) >= 2*time.Second {
				r.ReplaceLog(`image_sync`, `正在传输镜像：%s`, humanBytes(total))
				lastLog = time.Now()
			}
		}
		if readErr == io.EOF {
			r.ReplaceLog(`image_sync`, `镜像传输完成：%s`, humanBytes(total))
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}
