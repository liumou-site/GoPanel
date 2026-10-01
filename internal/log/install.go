/*
   GoPanel is a web hosting control panel (a fork of Nging)
   Copyright (C) 2018-present 坐公交也用券 <liumou.site@qq.com>

   This program is free software: you can redistribute it and/or modify
   it under the terms of the GNU Affero General Public License as published by
   the Free Software Foundation, either version 3 of the License, or
   (at your option) any later version.

   This program is distributed in the hope that it will be useful,
   but WITHOUT ANY WARRANTY; without even the implied warranty of
   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
   GNU Affero General Public License for more details.

   You should have received a copy of the GNU Affero General Public License
   along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

package logger

// install.go 安装向导专用日志：初始化过程的详细日志（建表、初始化数据、
// 逐条进度等）写入独立文件 install.log（随日志目录配置，默认 /var/log/gopanel），
// 不再刷屏主日志（stdout/主文件），降低 docker logs 与运行日志的噪音。
// 单文件上限与主日志一致（默认 20MB，配置文件 [log].max_size_mb 可改），
// 写入器按路径登记复用（见 file_target.go），随 Reload 重开、Close 释放。
// 文件不可用（如目录只读）时自动回退主 logger，绝不阻断安装。

import (
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const installLogFile = `install.log`

var (
	installMu     sync.Mutex
	installLogger *zap.Logger
)

// installLogPath 安装日志文件路径（与主日志同目录）
func installLogPath() string {
	return filepath.Join(logDir(), installLogFile)
}

// Install 返回安装向导专用 logger（仅写文件，追加语义保留安装历史，含 Debug 级明细）。
// 多次调用返回同一实例；目录 / 文件上限变化后由 Reload 经 ResetInstall 重开。
//
// 复用按路径登记的文件写入器（见 openFileWriterTarget）——
// 与 db-init.log / upgrade.log / 主日志同一约束：同一路径只保留一个常驻句柄，
// 单文件上限取全局配置（SetFileMaxSizeMB，默认 20MB）。
func Install() *zap.Logger {
	installMu.Lock()
	defer installMu.Unlock()
	if installLogger != nil {
		return installLogger
	}
	target := openFileWriterTarget(installLogPath())
	if target == nil {
		// 目录不可写等场景：回退主 logger，保证安装流程不中断
		installLogger = Logger
		return installLogger
	}
	installLogger = zap.New(
		zapcore.NewCore(
			zapcore.NewJSONEncoder(encoderConfig),
			target.WriteSyncer(),
			zap.NewAtomicLevelAt(zapcore.DebugLevel),
		),
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	return installLogger
}

// ResetInstall 重置安装日志（目录 / 文件上限变化后由 Reload 调用重开目标）。
// 追加语义：不截断旧内容，安装历史跨启动保留。
func ResetInstall() {
	installMu.Lock()
	p := installLogPath()
	installLogger = nil
	installMu.Unlock()
	closeFileWriterTarget(p)
}

// SyncInstall 落盘安装日志
func SyncInstall() {
	if installLogger != nil {
		_ = installLogger.Sync()
	}
}
