// upload.go 上传即时扫描：上传落盘前的拦截检查与命中处置。
package virus

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"

	"go.uber.org/zap"
)

// InspectUpload 上传落盘前的即时扫描（供文件管理域注入调用）。
//
// 语义：
//   - 模块 / 上传扫描关闭 → 放行；
//   - 引擎不可达 → 放行并告警（不让引擎故障把整站上传打死）；
//   - 超过单文件上限 → 按 oversize_policy 拒绝或放行；
//   - 命中 → 隔离 + 记一条命中 + 通知，并返回业务错误（上传接口据此拒绝）。
func (s *Service) InspectUpload(ctx context.Context, abs string) error {
	settings, err := s.Settings()
	if err != nil {
		return nil // 设置读不到时不拦截上传
	}
	if strings.Compare(settings.Enabled, virusdata.FlagOn) != 0 || strings.Compare(settings.UploadScan, virusdata.FlagOn) != 0 {
		return nil
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	limit := int64(settings.MaxFileMB) << 20
	if info.Size() > limit {
		if strings.Compare(settings.OversizePolicy, virusdata.OversizeReject) == 0 {
			return berrors.New(berrors.CodeVirusUploadOversize,
				fmt.Sprintf(`文件超过病毒扫描上限（%d MB），已拒绝上传；可在病毒扫描设置里调整上限或改为放行`, settings.MaxFileMB))
		}
		logger.Warn(`上传文件超过病毒扫描上限，未扫描`, zap.String(`path`, abs), zap.Int64(`size`, info.Size()))
		return nil
	}
	target, err := s.resolveEngine(settings)
	if err != nil {
		logger.Warn(`病毒扫描引擎解析失败，上传未拦截`, zap.Error(err))
		return nil
	}
	client, err := target.Client(120 * time.Second)
	if err != nil {
		logger.Warn(`病毒扫描引擎不可用，上传未拦截`, zap.Error(err))
		return nil
	}
	if err = client.Ping(ctx); err != nil {
		logger.Warn(`病毒扫描引擎不在线，上传未拦截`, zap.String(`engine`, target.Address), zap.Error(err))
		return nil
	}
	result, err := client.ScanFile(ctx, abs, info.Size())
	if err != nil {
		logger.Warn(`上传文件扫描失败，已放行`, zap.String(`path`, abs), zap.Error(err))
		return nil
	}
	if !result.Infected {
		return nil
	}
	s.recordDetection(&detectionInput{
		Path:         abs,
		Size:         info.Size(),
		Signature:    result.Signature,
		Source:       virusdata.SourceUpload,
		Settings:     settings,
		QuarantineOn: strings.Compare(settings.Quarantine, virusdata.FlagOn) == 0,
	})
	return berrors.New(berrors.CodeVirusUploadInfected,
		fmt.Sprintf(`文件被 ClamAV 判定为恶意（%s），已拒绝上传并隔离`, result.Signature))
}

// detectionInput 一处命中的处置参数。
type detectionInput struct {
	ScanId       uint // 关联扫描记录（上传扫描为 0）
	Path         string
	Size         int64
	Signature    string
	Source       string
	Settings     *virusdata.Setting
	QuarantineOn bool // 是否隔离（目录扫描可按单次请求覆盖全局设置）
}

// recordDetection 命中处置：按设置隔离 + 落命中记录 + 站内通知。
// 返回隔离区记录（未隔离为 nil）。隔离失败不改变「文件确实命中」这一事实，
// 只把动作降级为 report，避免因为磁盘问题丢掉检出结果。
func (s *Service) recordDetection(in *detectionInput) *virusdata.Quarantine {
	var quarantine *virusdata.Quarantine
	action := virusdata.ActionReport
	if in.QuarantineOn {
		if q, err := s.quarantineFile(in.Path, in.Signature, in.Size, in.Source); err != nil {
			logger.Error(`隔离命中文件失败`, zap.String(`path`, in.Path), zap.Error(err))
		} else {
			quarantine = q
			action = virusdata.ActionQuarantine
		}
	}
	finding := &virusdata.Finding{
		ScanId:    in.ScanId,
		Path:      in.Path,
		Signature: in.Signature,
		Size:      in.Size,
		Action:    action,
		Source:    in.Source,
	}
	if quarantine != nil {
		finding.QuarantineId = quarantine.Id
	}
	_ = s.repo.CreateFinding(finding)
	notifysvc.Svc.Publish(notifydata.LevelWarn, `病毒扫描发现威胁`,
		fmt.Sprintf(`文件 %s 命中 %s（处置：%s）`, in.Path, in.Signature, action))
	return quarantine
}

// quarantineFile 把命中文件移入隔离区并落记录。
func (s *Service) quarantineFile(path, signature string, size int64, source string) (*virusdata.Quarantine, error) {
	if err := ensureDirs(); err != nil {
		return nil, err
	}
	storedRel := filepath.Join(`virus`, `quarantine`,
		fmt.Sprintf(`%d-%s`, time.Now().UnixNano(), filepath.Base(path)))
	storedAbs := filepath.Join(`data`, storedRel)
	if err := os.MkdirAll(filepath.Dir(storedAbs), 0o700); err != nil {
		return nil, err
	}
	if err := moveFile(path, storedAbs); err != nil {
		return nil, err
	}
	record := &virusdata.Quarantine{
		OriginalPath: path,
		StoredPath:   storedRel,
		Signature:    signature,
		Size:         size,
		Status:       virusdata.QuarantineStored,
		Source:       source,
	}
	if err := s.repo.CreateQuarantine(record); err != nil {
		return nil, err
	}
	return record, nil
}

// moveFile 移动文件；跨文件系统时退化为复制 + 删除源文件。
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src) // #nosec G304 -- 源路径来自扫描结果 / 隔离操作，已校验为普通文件
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600) // #nosec G304 -- 目标路径由面板拼装
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err = out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return os.Remove(src)
}
