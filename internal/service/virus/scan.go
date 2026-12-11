// scan.go 扫描任务：目录遍历、并发扫描、命中处置与进度落库。
//
// 扫描跑在任务中心里（task.Svc），进度与日志走任务日志文件，扫描记录表只存
// 结构化结果 —— 与备份 / 商店安装等长任务同一套体验，前端不必为扫描另写轮询。
package virus

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// excludedDirs 扫描时不进入的伪文件系统目录。
func excludedDirs() []string {
	return []string{`/proc`, `/sys`, `/dev`, `/run`}
}

// panelVirusDir 面板本域数据目录（隔离区 + 临时文件），扫描时跳过。
func panelVirusDir() string {
	abs, err := filepath.Abs(dataDir())
	if err != nil {
		return dataDir()
	}
	return abs
}

// validateScanPath 校验扫描目标：必须绝对路径、必须存在、不能落在伪文件系统。
func validateScanPath(path string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(path))
	if strings.Compare(clean, ``) == 0 || !filepath.IsAbs(clean) {
		return ``, berrors.New(berrors.CodeInvalidInput, `扫描路径必须是绝对路径`)
	}
	for _, prefix := range excludedDirs() {
		if clean == prefix || strings.HasPrefix(clean, prefix+`/`) {
			return ``, berrors.New(berrors.CodeInvalidInput, `不支持扫描伪文件系统目录: `+prefix)
		}
	}
	if _, err := os.Stat(clean); err != nil {
		return ``, berrors.New(berrors.CodeInvalidInput, `扫描路径不存在或不可读: `+clean)
	}
	return clean, nil
}

// StartScan 创建扫描记录并启动后台任务。
func (s *Service) StartScan(req *virusdata.ScanRequest) (*virusdata.StartResult, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if strings.Compare(settings.Enabled, virusdata.FlagOn) != 0 {
		return nil, berrors.New(berrors.CodeInvalidInput, `病毒扫描模块未启用`)
	}
	target, err := validateScanPath(req.Path)
	if err != nil {
		return nil, err
	}
	engine, err := s.resolveEngine(settings)
	if err != nil {
		return nil, berrors.Wrap(berrors.CodeVirusEngineUnavailable, `未找到 ClamAV 引擎，请先在应用商店安装 ClamAV`, err)
	}
	client, err := engine.Client(5 * time.Second)
	if err != nil {
		return nil, berrors.Wrap(berrors.CodeVirusEngineUnavailable, `ClamAV 引擎地址不可用`, err)
	}
	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	pingErr := client.Ping(pingCtx)
	cancel()
	if pingErr != nil {
		return nil, berrors.Wrap(berrors.CodeVirusEngineUnavailable,
			fmt.Sprintf(`ClamAV 引擎不在线（%s）：请确认 ClamAV 应用已启动`, engine.Address), pingErr)
	}

	source := req.Source
	if strings.Compare(source, ``) == 0 {
		source = virusdata.SourceManual
	}
	scan := &virusdata.Scan{Target: target, Source: source, Status: virusdata.ScanPending}
	if err = s.repo.CreateScan(scan); err != nil {
		return nil, err
	}
	quarantine := settings.Quarantine
	if strings.Compare(req.Quarantine, virusdata.FlagOn) == 0 || strings.Compare(req.Quarantine, virusdata.FlagOff) == 0 {
		quarantine = req.Quarantine
	}
	name := `病毒扫描 ` + filepath.Base(target)
	taskID, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeVirus,
		Operate:      taskdata.OperateScan,
		Name:         name,
		ResourceUuid: `virus-scan`,
		ForceStop:    true,
		OnFinish: func(task *taskdata.Task) {
			s.finishScanFromTask(scan.Id, task)
		},
	}, tasksvc.Step{Name: `扫描文件`, Fn: s.scanStep(scan.Id, target, settings, quarantine)})
	if err != nil {
		scan.Status = virusdata.ScanFailed
		scan.Message = `创建扫描任务失败: ` + err.Error()
		scan.Finished = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
		_ = s.repo.UpdateScan(scan)
		return nil, err
	}
	scan.TaskId = taskID
	_ = s.repo.UpdateScan(scan)
	return &virusdata.StartResult{TaskId: taskID, ScanId: scan.Id}, nil
}

// finishScanFromTask 任务终态兜底：步骤异常退出（panic / 强杀）时把扫描记录
// 从 running 收敛到终态，避免页面上的记录永远转圈。
func (s *Service) finishScanFromTask(scanID uint, task *taskdata.Task) {
	scan, err := s.repo.ScanByID(scanID)
	if err != nil || scan == nil {
		return
	}
	if strings.Compare(scan.Status, virusdata.ScanRunning) != 0 && strings.Compare(scan.Status, virusdata.ScanPending) != 0 {
		return
	}
	switch task.Status {
	case taskdata.StatusSuccess:
		scan.Status = virusdata.ScanDone
	case taskdata.StatusCanceled:
		scan.Status = virusdata.ScanCanceled
	default:
		scan.Status = virusdata.ScanFailed
		if strings.Compare(scan.Message, ``) == 0 {
			scan.Message = `扫描任务异常结束`
		}
	}
	if scan.Finished == 0 {
		scan.Finished = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
	}
	_ = s.repo.UpdateScan(scan)
}
