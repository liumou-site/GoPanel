package lxcapi

// images_pull_download.go 拉取过程的进度输出与带进度的文件下载。
//
// 从 images_pull.go 拆出（单文件 250 行门禁）：拉取挂到后台任务时，
// 下载进度经 pullLogger 写进任务日志，用户在任务中心能实时看到过程输出。

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// pullLogger 拉取过程的进度输出通道（任务模式下指向任务日志）。
type pullLogger struct {
	ctx     context.Context
	logf    func(format string, args ...any)
	percent func(percent int) // 可选下载百分比回调
	total   int64             // 当前下载文件总字节数（Content-Length，未知为 0）
}

// log 输出一行过程日志；未挂日志通道时静默。
func (p pullLogger) log(format string, args ...any) {
	if p.logf == nil {
		return
	}
	p.logf(format, args...)
}

// downloadToFile 下载单个文件并周期性输出进度。
func downloadToFile(p pullLogger, rawURL, dst string) error {
	req, err := http.NewRequestWithContext(p.ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set(`User-Agent`, `lxc/5.0.2 compat:7`)
	resp, err := pullHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`HTTP %d: %s`, resp.StatusCode, rawURL)
	}
	// #nosec G304 -- dst 由缓存目录和固定文件名组成，不接受任意用户路径。
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	p.total = resp.ContentLength
	p.log(`  开始下载 %s（%s）`, filepath.Base(dst), humanBytes(resp.ContentLength))
	copied, err := copyWithProgress(p, f, resp.Body)
	if err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	p.log(`✔ 已保存 %s（%s）`, filepath.Base(dst), humanBytes(copied))
	return nil
}

// copyWithProgress 拷贝并每 2 秒输出一次已下载字节数。
func copyWithProgress(p pullLogger, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 256<<10)
	var copied int64
	last := time.Now()
	lastPercent := -1
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				return copied, writeErr
			}
			copied += int64(n)
			if p.percent != nil && p.total > 0 {
				pct := int(copied * 100 / p.total)
				if pct > 100 {
					pct = 100
				}
				if pct != lastPercent {
					lastPercent = pct
					p.percent(pct)
				}
			}
			if time.Since(last) >= 2*time.Second {
				last = time.Now()
				p.log(`… 已下载 %s`, humanBytes(copied))
			}
		}
		if readErr == io.EOF {
			return copied, nil
		}
		if readErr != nil {
			return copied, readErr
		}
	}
}

// humanBytes 字节数的可读文本（任务日志用）。
func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf(`%.2f GiB`, float64(n)/float64(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf(`%.1f MiB`, float64(n)/float64(1<<20))
	case n >= 1024:
		return fmt.Sprintf(`%.0f KiB`, float64(n)/1024)
	default:
		return fmt.Sprintf(`%d B`, n)
	}
}
