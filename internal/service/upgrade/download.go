// download.go 发布附件下载与「重启后替换」的落地逻辑。
//
// 发布附件自 v5.x 起是 `.tar.gz`（先压缩再上传，ISSUE #238）：
// 下载的是压缩包，落地的是**解压后的裸二进制**（校验压缩包 SHA256SUMS →
// 解包 → ELF 校验），因此下游 ApplyPending / 回滚只面对裸二进制。
//
// 与 ip-switching 的差异：GoPanel 是常驻的 Linux 服务（systemd 管理），
// 面板自身重启会中断正在访问的用户，因此这里不在下载完成后立即自杀替换，
// 而是「下载 → 校验 → 落盘为待替换文件 → 用户重启面板生效」：
//
//  1. DownloadLatest 下载并校验附件，写入「程序所在目录」的 GoPanel.update
//     （与程序同目录才能在同一文件系统内原子改名）
//  2. 进程收到重启（systemd restart 或面板内「重启」）后，ApplyPending 在
//     任何服务逻辑之前完成替换（旧二进制备份为 GoPanel.bak）
//
// 这样既不打断服务，也能保证升级进程本身可回滚。
package upgrade

import (
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"fmt"
	"os"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
	"go.uber.org/zap"
)

// 升级状态
const (
	statusIdle        = `idle`
	statusDownloading = `downloading`
	statusDownloaded  = `downloaded`
	statusReplacing   = `replacing`
	statusDone        = `done`
	statusError       = `error`
)

// DownloadResult 下载结果
type DownloadResult struct {
	Version string `json:"version"` // 版本号
	Path    string `json:"path"`    // 已下载文件路径
	Size    int64  `json:"size"`    // 文件大小（字节）
	SHA256  string `json:"sha256"`  // 文件 SHA-256 校验和
	// ChecksumVerified 本次是否真正比对过发布方 / 调用方给出的摘要。
	// 下载路径在发布方未提供 SHA256SUMS 时为 false；上传路径在调用方未提供时为 false
	ChecksumVerified bool `json:"checksum_verified"`
}

// DownloadLatest 下载最新发布附件到待替换位置（异步执行，进度通过 Progress 轮询）
// 返回 error 表示参数校验失败（真正的下载结果通过进度接口反馈）。
func (s *Service) DownloadLatest(url string) error {
	s.init()
	if err := s.ensureDownloadable(url); err != nil {
		return err
	}
	if !s.beginDownload() {
		return fmt.Errorf(`已有升级任务正在执行，请稍后再试`)
	}
	target := pendingFilePath()
	go func() {
		result, err := s.download(url, target)
		if err != nil {
			logger.UpgradeError(`下载升级包失败`, zap.Error(err))
			s.setProgress(upgradedata.Progress{Status: statusError, Message: err.Error()})
			publishNotify(notifydata.LevelError, `升级包下载失败`, err.Error())
			return
		}
		s.mu.Lock()
		s.pendingPath = result.Path
		s.pendingVersion = result.Version
		s.pendingSource = upgradedata.RecordSourceManual
		s.mu.Unlock()
		s.savePendingMeta(result.Version, upgradedata.RecordSourceManual)
		s.record(upgradedata.RecordParams{
			Action:    upgradedata.RecordActionDownload,
			Source:    upgradedata.RecordSourceManual,
			ToVersion: result.Version,
			Success:   true,
			Message:   downloadMessage(result.Size, result.ChecksumVerified),
		})
		logger.UpgradeInfo(`升级包已就绪`,
			zap.String(`version`, result.Version),
			zap.String(`path`, result.Path),
			zap.Int64(`size`, result.Size))
		publishNotify(notifydata.LevelInfo, `升级包已就绪（v`+result.Version+`）`,
			downloadMessage(result.Size, result.ChecksumVerified))
		s.setProgress(upgradedata.Progress{
			Status:  statusDownloaded,
			Message: downloadMessage(result.Size, result.ChecksumVerified),
			Percent: 100,
			Current: result.Size,
			Total:   result.Size,
		})
	}()
	return nil
}

// downloadMessage 下载结果文案：发布方没给 SHA256SUMS 时如实说明校验少了一层，
// 否则用户会以为下载过程已经过发布方摘要比对
func downloadMessage(size int64, verified bool) string {
	if verified {
		return `升级包已下载完成并通过校验和比对（` + formatBytes(size) + `），重启面板后生效`
	}
	return `升级包已下载完成（` + formatBytes(size) + `，发布方未提供 SHA256SUMS，仅校验了包内二进制格式），重启面板后生效`
}

// beginDownload 抢占下载锁并置为「下载中」。
// 两步在同一把锁内完成，避免并发请求同时在锁外通过检查（TOCTOU）。
func (s *Service) beginDownload() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.Compare(s.progress.Status, statusDownloading) == 0 || strings.Compare(s.progress.Status, statusReplacing) == 0 {
		return false
	}
	s.progress = upgradedata.Progress{
		Status:    statusDownloading,
		Message:   `正在连接发布服务器…`,
		UpdatedAt: time.Now().Unix(),
	}
	return true
}

// download 下载发布附件（.tar.gz）→ 校验 → 解出裸二进制落到 target。
//
// 落地的是**解压后的裸二进制**：ApplyPending 只需把它 rename 到程序位置，
// 与压缩包形态解耦（压缩只发生在传输环节）。
func (s *Service) download(url, target string) (*DownloadResult, error) {
	if strings.Compare(strings.TrimSpace(url), ``) == 0 {
		return nil, fmt.Errorf(`下载地址为空`)
	}
	if strings.Compare(s.method(), MethodBinary) != 0 {
		return nil, fmt.Errorf(`当前部署方式不支持在线升级，请按提示使用其它方式`)
	}
	version := versionFromURL(url)
	assetName := assetNameFromURL(url)
	client := httpx.Client(downloadTimeout)
	pkgPath, err := s.fetchPackage(client, url, target, version)
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(pkgPath) }()
	// 发布方提供 SHA256SUMS 时比对**附件本体**（压缩包），与构建脚本对归档算摘要的
	// 口径一致，防止传输损坏或源被篡改。
	// verified=false 只在「发布方未提供汇总文件」时出现；取不到或条目缺失都算失败，
	// 因为那意味着这一重校验没有生效 —— 不能当作通过。
	sum := sha256File(pkgPath)
	verified, err := verifyAgainstChecksum(client, url, assetName, sum)
	if err != nil {
		return nil, err
	}
	if !verified {
		logger.UpgradeWarn(`发布方未提供 SHA256SUMS，本次升级只做了包内格式校验（建议启用签名化发布）`,
			zap.String(`asset`, assetName))
	}
	binaryPath, err := extractPackage(pkgPath, assetName)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(binaryPath, target); err != nil {
		_ = os.Remove(binaryPath)
		return nil, fmt.Errorf(`保存升级包失败: %w`, err)
	}
	// #nosec G302 -- target 是面板自身的可执行文件，必须保留可执行位
	_ = os.Chmod(target, 0o755)
	// Size 取落盘后的裸二进制体积（与压缩包下载字节数不同）
	size := int64(0)
	if info, statErr := os.Stat(target); statErr == nil {
		size = info.Size()
	}
	// 同目录写权限不足时给出更明确的提示（systemd 场景下常见）
	return &DownloadResult{
		Version:          version,
		Path:             target,
		Size:             size,
		SHA256:           sha256File(target),
		ChecksumVerified: verified,
	}, nil
}
