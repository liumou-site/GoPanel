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
	"strings"

	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// CheckAndDownload 检查更新；发现可用新版本时同步下载升级包到待替换位置。
//
// 与面板路径的唯一差异：下载在当前 goroutine 内等待完成，调用方拿到结果即可
// 判断「升级包是否已就绪」，不需要轮询进度接口。
//
//	source   — 升级记录的触发来源（auto / cli / node，见 model 常量）
//	info     — 本次检查结果（含 HasUpdate / Message / DownloadURL）
//	enqueued — 是否真的下载了升级包（已是最新、版本被忽略、非二进制形态时为 false）
//	err      — 下载过程中的错误；检查本身失败不算错误（见 info.Message）
func (s *Service) CheckAndDownload(source string) (upgradedata.Info, bool, error) {
	info := s.Check()
	if !s.shouldDownload(info) {
		return info, false, nil
	}
	if err := s.downloadNow(info.DownloadURL, source); err != nil {
		return info, false, err
	}
	return info, true, nil
}

// CheckAndDownloadForce 强制重装当前通道的最新发布（-upgrade=force）。
//
// 跳过三类常规升级的闸门：版本比较（已是最新 / 本地版本更新不自动降级）、
// 忽略清单、升级弹窗状态——只要当前通道能解析出最新版本与可用附件地址，
// 就下载升级包落盘为待替换文件（已存在的待替换包直接覆盖），重启即重装。
// 典型场景：升级失败回滚后重装同版本、二进制损坏后恢复、镜像重打后同步。
// 通道禁用（GOPANEL_UPGRADE_DISABLED）或解析不出附件时如实报错，不做猜测。
func (s *Service) CheckAndDownloadForce() (upgradedata.Info, bool, error) {
	info := s.Check()
	if strings.Compare(info.LatestVersion, ``) == 0 {
		return info, false, fmt.Errorf(`无法解析当前通道的最新版本：%s`, info.Message)
	}
	if strings.Compare(info.DownloadURL, ``) == 0 {
		return info, false, fmt.Errorf(
			`当前部署方式（%s）没有可用的发布附件，无法在线重装，请到发布页手动下载：%s`,
			info.Method, info.ReleaseURL)
	}
	if err := s.downloadNow(info.DownloadURL, upgradedata.RecordSourceCLI); err != nil {
		return info, false, err
	}
	// 强制语义下无论版本比较结果如何都算「已就绪」，HasUpdate 置位让
	// 退出码与提示走「升级包已下载」分支
	info.HasUpdate = true
	info.Message = `已强制下载当前通道最新发布（v` + info.LatestVersion + `），重启面板即重装生效`
	logger.UpgradeInfo(`强制重装：已下载当前通道最新发布`, zap.String(`version`, info.LatestVersion))
	return info, true, nil
}

// shouldDownload 该检查结果是否需要下载升级包
func (s *Service) shouldDownload(info upgradedata.Info) bool {
	if !info.HasUpdate || info.Ignored || strings.Compare(info.DownloadURL, ``) == 0 {
		// 已是最新 / 被忽略 / 无可用附件（manual 形态）：只提示不下载
		return false
	}
	return true
}

// downloadNow 同步执行一次下载并把进度收敛到终态。
// 下载失败时进度状态同步置为 error，与面板下载路径的语义一致。
// 成功后记录下载升级包（source 作为升级记录的触发来源）。
func (s *Service) downloadNow(url, source string) error {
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
	s.pendingVersion = result.Version
	s.pendingSource = source
	s.mu.Unlock()
	s.savePendingMeta(result.Version, source)
	s.record(upgradedata.RecordParams{
		Action:    upgradedata.RecordActionDownload,
		Source:    source,
		ToVersion: result.Version,
		Success:   true,
		Message:   downloadMessage(result.Size, result.ChecksumVerified),
	})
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
	s.pendingVersion = ``
	s.pendingSource = ``
	s.progress = upgradedata.Progress{Status: statusIdle, Message: `已取消待生效的升级包`}
	s.mu.Unlock()
	clearPendingMeta()
	if strings.Compare(path, ``) == 0 {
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
