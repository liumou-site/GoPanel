// upload.go 手动上传升级包：与在线下载共用同一套校验、解包与落盘路径。
//
// 上传的升级包 = 在线下载的发布附件本体（`.tar.gz`，包内为同名裸二进制，
// 见 ISSUE #238），解包 + ELF 校验后落盘为「程序同目录的 GoPanel.update」，
// 与 DownloadLatest 的产物完全同构；重启面板（POST /upgrade/restart）后由
// ApplyPending 在启动最早期完成替换（旧程序备份为 GoPanel.bak，可回滚）。
//
// 摘要是**一重要求**：在线下载能顺手取同级的 SHA256SUMS，上传这条路取不到，
// 所以由调用方显式提供（粘贴摘要文本或整份 SHA256SUMS），见 UploadChecksum。
// 拿不到摘要时按存档摘要（二重）放行，并回显实际摘要供用户与发布页核对 ——
// 这是刻意保留的可用性出口：否则离线环境将无法用上传方式升级。
package upgrade

import (
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// UploadChecksum 上传升级包时调用方提供的摘要凭据。
type UploadChecksum struct {
	// Sums 摘要文本：可以是整份 SHA256SUMS，也可以只写「摘要 + 文件名」一行；
	// 为空表示调用方没有提供，此时回显实际摘要但不再比对。
	Sums string
	// AssetName 摘要文本中应查找的文件名；为空时取上传文件名。
	AssetName string
}

// SaveUpload 保存手动上传的升级包（multipart 的 file 字段内容）。
//
//	checksum 为可选摘要凭据，见 UploadChecksum。
//	返回 error 表示准入校验或完整性校验失败（消息可直接展示给用户）。
func (s *Service) SaveUpload(src io.Reader, filename string, checksum UploadChecksum) (*DownloadResult, error) {
	s.init()
	if strings.Compare(s.method(), MethodBinary) != 0 {
		return nil, fmt.Errorf(`当前部署方式不支持上传升级（仅 Linux 二进制部署支持）`)
	}
	if strings.Compare(s.progress.Status, statusDownloading) == 0 || strings.Compare(s.progress.Status, statusReplacing) == 0 {
		return nil, fmt.Errorf(`已有升级任务正在执行，请稍后再试`)
	}
	target := pendingFilePath()
	pkgPath, err := spoolUpload(src, filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(pkgPath) }()
	// 附件名以调用方给的文件名为准；缺失时按本机架构推断（用户从 Release 页下载的名字）
	assetName := resolveAssetName(filename, s.cfg.GOOS, s.cfg.GOARCH)
	// 摘要比对针对**附件本体**（压缩包），与下载路径及构建脚本口径一致
	sum := sha256File(pkgPath)
	verified, err := verifyUploadChecksum(checksum, assetName, sum)
	if err != nil {
		return nil, err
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
	s.mu.Lock()
	s.pendingPath = target
	s.pendingSource = upgradedata.RecordSourceManual
	s.mu.Unlock()
	// 上传路径拿不到包内版本号（元数据版本留空），来源标记为手动
	s.savePendingMeta(``, upgradedata.RecordSourceManual)
	size := int64(0)
	if info, statErr := os.Stat(target); statErr == nil {
		size = info.Size()
	}
	s.setProgress(upgradedata.Progress{
		Status:  statusDownloaded,
		Message: uploadMessage(size, verified),
		Percent: 100,
		Current: size,
		Total:   size,
	})
	return &DownloadResult{
		Path:             target,
		Size:             size,
		SHA256:           sha256File(target),
		ChecksumVerified: verified,
	}, nil
}

// uploadMessage 上传结果文案：没比对过摘要时必须说清楚，不能让用户以为已经校验过
func uploadMessage(size int64, verified bool) string {
	if verified {
		return `升级包已上传并通过摘要校验（` + formatBytes(size) + `），重启面板后生效`
	}
	return `升级包已上传（` + formatBytes(size) + `，未提供摘要，仅校验了包内二进制格式），重启面板后生效`
}

// resolveAssetName 上传文件名 → 发布附件名；缺失时按本机平台推断
func resolveAssetName(filename, goos, goarch string) string {
	name := strings.TrimSpace(filepath.Base(filename))
	if strings.Compare(name, ``) == 0 || strings.Compare(name, `.`) == 0 {
		return AssetName(goos, goarch)
	}
	return name
}

// verifyUploadChecksum 比对调用方提供的摘要。
//
// 返回的 bool 表示是否真正比对过：未提供摘要时返回 (false, nil)，由调用方回显
// 实际摘要并在文案中提示未校验；提供了却对不上 / 解析不出条目则一律拒绝。
func verifyUploadChecksum(checksum UploadChecksum, assetName, actual string) (bool, error) {
	if strings.Compare(strings.TrimSpace(checksum.Sums), ``) == 0 {
		return false, nil
	}
	name := strings.TrimSpace(checksum.AssetName)
	if strings.Compare(name, ``) == 0 {
		name = assetName
	}
	if err := verifyChecksumText(checksum.Sums, name, actual); err != nil {
		return false, err
	}
	return true, nil
}

// spoolUpload 把上传流落到临时文件并做压缩包基础校验，返回临时文件路径
func spoolUpload(src io.Reader, dir string) (string, error) {
	tmp, err := os.CreateTemp(dir, pendingFileName+`-*.tmp`)
	if err != nil {
		return ``, fmt.Errorf(`创建临时文件失败: %w`, err)
	}
	tmpPath := tmp.Name()
	_, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`保存上传内容失败: %w`, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`写入临时文件失败: %w`, closeErr)
	}
	// 与在线下载同一准入：只认 gzip 魔数，
	// 体积下限与 ELF 校验留给解包后的裸二进制（verifyDownloaded）
	if !isGzip(tmpPath) {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`上传文件不是有效的升级包（需为 .tar.gz 压缩包）`)
	}
	return tmpPath, nil
}
