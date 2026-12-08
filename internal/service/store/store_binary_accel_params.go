// store_binary_accel_params.go GitHub 加速下载的参数结构体（gvt 参数数量门禁）。
package service

import (
	"context"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// accelDownloadParams 聚合加速下载入口入参。
type accelDownloadParams struct {
	Runner   *tasksvc.Runner
	WorkDir  string
	RawURL   string
	FileName string // 落盘文件名：binary 为 archive.tar.gz，package 为 package.deb / package.rpm
	Config   settingsstore.GithubAccelSettings
}

// accelTryParams 聚合单候选下载的全部入参。
type accelTryParams struct {
	Ctx       context.Context
	Base      accelDownloadParams
	Archive   string
	Candidate string
	Digest    string
}

// accelRaceParams 聚合双路竞速的全部入参。
type accelRaceParams struct {
	Ctx        context.Context
	Base       accelDownloadParams
	Archive    string
	Candidates []string
	Digest     string
}

// downloadPathParams 聚合子进程下载的全部入参。
type downloadPathParams struct {
	Ctx     context.Context
	Runner  *tasksvc.Runner
	Dest    string
	URL     string
	Timeout int
}
