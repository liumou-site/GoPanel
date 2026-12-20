// download_transfer.go 发布附件的传输环节：流式下载与进度上报。
package upgrade

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
)

// maxUpgradePackageBytes 升级包传输体积上限，防止被超大响应写满磁盘。
const maxUpgradePackageBytes = int64(512) << 20

// configureDownloadRedirects 限制升级下载重定向：最多 3 次，且只允许同源 HTTPS
// 重定向，避免被发布源 30x 引导到内网或其他主机（SSRF / 任意文件下载）。
func configureDownloadRedirects(client *http.Client, original string) {
	base, err := url.Parse(strings.TrimSpace(original))
	if err != nil {
		return
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf(`升级包下载重定向次数过多`)
		}
		if !strings.EqualFold(req.URL.Scheme, `https`) {
			return fmt.Errorf(`升级包下载禁止重定向到非 HTTPS 地址`)
		}
		if base != nil && !strings.EqualFold(req.URL.Host, base.Host) {
			return fmt.Errorf(`升级包下载禁止跨主机重定向`)
		}
		return nil
	}
}

// fetchPackage 流式下载发布附件到目标目录的临时文件，返回临时文件路径
func (s *Service) fetchPackage(client *http.Client, url, target, version string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return ``, fmt.Errorf(`下载失败: %w`, err)
	}
	if resp == nil {
		return ``, fmt.Errorf(`下载失败: 响应为空`)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ``, fmt.Errorf(`发布服务器返回 HTTP %d`, resp.StatusCode)
	}
	// 写第一个字节之前先核分区剩余空间：写满会把升级停在「半截临时文件」上，
	// 而真正的解法是清盘。Content-Length 缺失（分块传输）时放行，交给解包前的检查兜底。
	if resp.ContentLength > maxUpgradePackageBytes {
		return ``, fmt.Errorf(`升级包过大（上限 %d MB）`, maxUpgradePackageBytes>>20)
	}
	if err := ensureDiskSpace(filepath.Dir(target), resp.ContentLength); err != nil {
		return ``, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), pendingFileName+`-*.tmp`)
	if err != nil {
		return ``, fmt.Errorf(`创建临时文件失败: %w`, err)
	}
	tmpPath := tmp.Name()
	_, copyErr := s.copyWithProgress(tmp, resp.Body, resp.ContentLength, version)
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return ``, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`写入临时文件失败: %w`, closeErr)
	}
	// 附件本体是压缩包：此处只认 gzip 魔数，
	// 体积下限与 ELF 校验留给解包后的裸二进制（verifyDownloaded）
	if !isGzip(tmpPath) {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`下载内容不是有效的升级包（.tar.gz），已拒绝`)
	}
	return tmpPath, nil
}

// copyWithProgress 流式写入并上报进度（每写一块更新一次，前端按固定间隔轮询）
func (s *Service) copyWithProgress(dst io.Writer, src io.Reader, total int64, version string) (int64, error) {
	if total <= 0 {
		total = 1
	}
	buf := make([]byte, 64*1024)
	var written int64
	lastLog := int64(0)
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				return written, fmt.Errorf(`写入升级包失败: %w`, writeErr)
			}
			written += int64(n)
			if written > maxUpgradePackageBytes {
				return written, fmt.Errorf(`升级包过大（上限 %d MB）`, maxUpgradePackageBytes>>20)
			}
			percent := int(float64(written) / float64(total) * 100)
			if percent > 99 {
				percent = 99
			}
			if written-lastLog > 4<<20 {
				lastLog = written
			}
			s.setProgress(upgradedata.Progress{
				Status:  statusDownloading,
				Message: fmt.Sprintf(`正在下载 v%s… %d%%（%s/%s）`, version, percent, formatBytes(written), formatBytes(total)),
				Percent: percent,
				Current: written,
				Total:   total,
			})
		}
		if readErr != nil {
			if readErr == io.EOF {
				return written, nil
			}
			return written, fmt.Errorf(`下载中断: %w`, readErr)
		}
	}
}
