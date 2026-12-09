// import.go 镜像归档导入（等价 docker load，服务端不留存副本）。
package container

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// ErrUnsupportedArchive 归档后缀不受支持。
var ErrUnsupportedArchive = errors.New(`不支持的镜像归档格式`)

// importTimeout 镜像导入超时（大镜像在引擎侧解包可能耗时数分钟）。
const importTimeout = 30 * time.Minute

// allowedArchiveSuffix 允许的归档后缀。
var allowedArchiveSuffix = []string{`.tar`, `.tar.gz`, `.tgz`, `.tar.zst`, `.tar.xz`, `.tar.bz2`}

// ImportResult 镜像导入结果。
type ImportResult struct {
	// Loaded 本次载入的镜像引用（如 nginx:latest）
	Loaded []string `json:"loaded"`
	// Output Docker 引擎原始输出
	Output string `json:"output"`
}

// ImportImage 流式导入镜像归档。
// reader 内容直接转交 Docker 引擎，服务端不落盘，因此不受单机磁盘容量限制。
func (s *Service) ImportImage(ctx context.Context, reader io.Reader, filename string) (*ImportResult, error) {
	if !supportedArchive(filename) {
		return nil, ErrUnsupportedArchive
	}
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	return importImageWithClient(ctx, cli, reader, filename)
}

// importImageWithClient 使用指定引擎客户端导入镜像（任务固定端点后调用）。
func importImageWithClient(ctx context.Context, cli *client.Client, reader io.Reader, filename string) (*ImportResult, error) {
	if !supportedArchive(filename) {
		return nil, ErrUnsupportedArchive
	}
	res, err := cli.ImageLoad(ctx, reader, client.ImageLoadWithQuiet(false))
	if err != nil {
		logger.Error(`导入镜像归档失败`, zap.String(`file`, filename), zap.Error(err))
		return nil, err
	}
	defer func() { _ = res.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res, 1<<20))
	if err != nil {
		return nil, err
	}
	output := string(raw)
	result := &ImportResult{Output: output, Loaded: parseLoadedImages(output)}
	logger.Info(`导入镜像归档完成`,
		zap.String(`file`, filename), zap.Int(`loaded`, len(result.Loaded)))
	return result, nil
}

// supportedArchive 判断文件名后缀是否受支持。
func supportedArchive(filename string) bool {
	name := strings.ToLower(strings.TrimSpace(filename))
	for _, suffix := range allowedArchiveSuffix {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// parseLoadedImages 从引擎输出中解析「Loaded image: <名>」行。
func parseLoadedImages(output string) []string {
	loaded := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		text := strings.TrimSpace(line)
		lower := strings.ToLower(text)
		idx := strings.Index(lower, `loaded image`)
		if idx < 0 {
			continue
		}
		rest := strings.TrimSpace(strings.TrimLeft(text[idx+len(`loaded image`):], `: `))
		// 新引擎可能一次返回多个引用：「a:latest, b:latest」
		for _, ref := range strings.Split(rest, `,`) {
			ref = strings.TrimSpace(ref)
			if strings.Compare(ref, ``) == 0 || seen[ref] {
				continue
			}
			seen[ref] = true
			loaded = append(loaded, ref)
		}
	}
	return loaded
}
