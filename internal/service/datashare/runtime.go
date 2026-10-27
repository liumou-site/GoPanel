// runtime.go 上报内容里的「本机事实」来源（版本 / 通道 / 发行包 / 系统 / 架构）。
//
// 为什么用注入的函数而不是直接 import bootstrap：
//   bootstrap 本身 import 了 service/upgrade，而 upgrade 的「重启生效」链路要
//   调本包的 ReportUpgrade —— 直接 import 会形成
//     bootstrap → upgrade → datashare → bootstrap 的循环。
//   版本这类事实本来就是「启动期注入的运行信息」，由装配层（internal/app）
//   一行 SetBuildInfo 注入最省事，也把依赖方向扳回单向。
package datashare

import "runtime"

// BuildInfo 构建期事实（上报只用这五个字段）。
type BuildInfo struct {
	// Version 版本号（如 1.2.3 / dev）
	Version string
	// Channel 版本类型（stable / dev）
	Channel string
	// Package 发行包标识（free / pro）
	Package string
}

// buildInfo 当前进程的构建期事实（装配层注入；未注入时全空，上报照发但不带版本）。
var buildInfo BuildInfo

// SetBuildInfo 注入构建期事实（启动编排调用一次）。
func SetBuildInfo(info BuildInfo) { buildInfo = info }

// runtimeGOOS 编译目标操作系统（linux / darwin / windows）。
func runtimeGOOS() string { return runtime.GOOS }

// runtimeGOARCH 编译目标架构（amd64 / arm64 / arm / 386）。
func runtimeGOARCH() string { return runtime.GOARCH }
