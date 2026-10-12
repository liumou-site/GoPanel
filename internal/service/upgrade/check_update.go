// check_update.go 命令行升级（GoPanel -upgrade）用的一条龙升级：
// 检查更新 → 下载升级包 → 落盘为「待替换」文件，重启面板即生效。
//
// 面板内升级是「检查 → 用户点下载 → 用户点重启」三步（每步一次 HTTP 请求），
// 而命令行只有一次执行机会，因此这里把三步串成一次调用：CheckAndDownload。
// 本文件不做任何 gin / 前端相关的事，进度仍走 Service.progress（同一套状态机）。
package upgrade

import (
	"fmt"
	"os"

	notifydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/notify"
	upgradedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"go.uber.org/zap"
)

// CheckAndDownload 检查更新；发现可用新版本时同步下载升级包到待替换位置。
//
// 与面板路径的唯一差异：下载在当前 goroutine 内等待完成，调用方拿到结果即可
// 判断「升级包是否已就绪」，不需要轮询进度接口。
//
//	info     — 本次检查结果（含 HasUpdate / Message / DownloadURL）
//	enqueued — 是否真的下载了升级包（已是最新、版本被忽略、非二进制形态时为 false）
//	err      — 下载过程中的错误；检查本身失败不算错误（见 info.Message）
func (s *Service) CheckAndDownload() (upgradedata.Info, bool, error) {
	info := s.Check()
	if !s.shouldDownload(info) {
		return info, false, nil
	}
	if err := s.downloadNow(info.DownloadURL); err != nil {
		return info, false, err
	}
	return info, true, nil
}

// shouldDownload 该检查结果是否需要下载升级包
func (s *Service) shouldDownload(info upgradedata.Info) bool {
	if !info.HasUpdate || info.Ignored || info.DownloadURL == `` {
		// 已是最新 / 被忽略 / 无可用附件（manual 形态）：只提示不下载
		return false
	}
	return true
}

// downloadNow 同步执行一次下载并把进度收敛到终态。
// 下载失败时进度状态同步置为 error，与面板下载路径的语义一致。
func (s *Service) downloadNow(url string) error {
	if err := s.ensureDownloadable(url); err != nil {
		return err
	}
	if !s.beginDownload() {
		return fmt.Errorf(`已有升级任务正在执行，请稍后再试`)
	}
	result, err := s.download(url, pendingFilePath())
	if err != nil {
		s.setProgress(upgradedata.Progress{Status: statusError, Message: err.Error()})
		logger.UpgradeError(`下载升级包失败（命令行）`, zap.Error(err))
		return err
	}
	s.mu.Lock()
	s.pendingPath = result.Path
	s.mu.Unlock()
	s.setProgress(upgradedata.Progress{
		Status:  statusDownloaded,
		Message: downloadMessage(result.Size, result.ChecksumVerified),
		Percent: 100,
		Current: result.Size,
		Total:   result.Size,
	})
	logger.UpgradeInfo(`升级包已就绪（命令行）`,
		zap.String(`version`, result.Version),
		zap.String(`path`, result.Path),
		zap.Int64(`size`, result.Size))
	publishNotify(notifydata.LevelInfo, `升级包已就绪（v`+result.Version+`）`,
		downloadMessage(result.Size, result.ChecksumVerified))
	return nil
}

// ClearPending 删除待替换的升级包并复位进度（幂等：没有升级包时同样返回 false）。
// 返回是否真的删掉了文件。存在意义：磁盘上留着旧升级包时，任何一次重启都会
// 被 ApplyPending 替换上去，用户「取消升级」的诉求就是这个文件。
func (s *Service) ClearPending() bool {
	path := pendingFilePath()
	s.mu.Lock()
	s.pendingPath = ``
	s.progress = upgradedata.Progress{Status: statusIdle, Message: `已取消待生效的升级包`}
	s.mu.Unlock()
	if path == `` {
		return false
	}
	if err := os.Remove(path); err != nil {
		if !os.IsNotExist(err) {
			logger.UpgradeWarn(`删除待替换升级包失败`, zap.String(`path`, path), zap.Error(err))
		}
		return false
	}
	return true
}
