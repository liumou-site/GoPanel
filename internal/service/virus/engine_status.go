// engine_status.go 引擎状态探测与提示转译。
package virus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
)

// EngineStatus 探测引擎并返回状态。
func (s *Service) EngineStatus(settings *virusdata.Setting) virusdata.EngineStatus {
	status := virusdata.EngineStatus{SignatureAgeDays: -1}
	target, err := s.resolveEngine(settings)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Installed = true
	status.Mode = target.Mode
	status.Address = target.Address
	status.Container = target.Container
	status.DefsDir = target.DefsDir
	if strings.Compare(target.DefsDir, ``) != 0 {
		status.DefsSize = dirSize(target.DefsDir)
	}
	client, err := target.Client(5 * time.Second)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = client.Ping(ctx); err != nil {
		status.Error = describeEngineError(err)
		return status
	}
	status.Online = true
	raw, err := client.Version(ctx)
	if err != nil {
		status.Error = describeEngineError(err)
		return status
	}
	engine, sigVersion, sigDate, age := parseSignatureInfo(raw)
	status.Version = engine
	status.SignatureVersion = sigVersion
	status.SignatureDate = sigDate
	status.SignatureAgeDays = age
	status.SignatureStale = age > 7
	if strings.Compare(engine, ``) == 0 {
		status.Version = strings.TrimSpace(raw)
	}
	return status
}

// describeEngineError 把探测错误转成用户能读懂的提示。
func describeEngineError(err error) string {
	if err == nil {
		return ``
	}
	if strings.Contains(err.Error(), ErrEngineUnavailable.Error()) {
		return `引擎未启动或地址不可达：` + err.Error()
	}
	return err.Error()
}

// dirSize 统计目录占用（只统计普通文件，忽略读不到的条目）。
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // 目录不可读时跳过，状态页给 0 比整体失败更有用
		}
		if info, statErr := d.Info(); statErr == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// defsDir 当前目标的病毒库目录（未解析出目标时按应用默认位置）。
func (s *Service) defsDir(settings *virusdata.Setting) string {
	target, err := s.resolveEngine(settings)
	if err != nil || strings.Compare(target.DefsDir, ``) == 0 {
		return hostDefsDir
	}
	return target.DefsDir
}
