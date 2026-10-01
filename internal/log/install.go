/*
   GoPanel is a web hosting control panel (a fork of Nging)
   Copyright (C) 2018-present 坐公交也用券 <liumou.site@qq.com>

   This program is free software: you can redistribute it and/or modify
   it under the terms of the GNU Affero General Public License as published
   by the Free Software Foundation, either version 3 of the License, or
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
// 逐条进度等）写入独立文件 data/logs/install.log（随 GOPANEL_LOG_DIR），
// 不再刷屏主日志（stdout/主文件），降低 docker logs 与运行日志的噪音。
// 文件不可用（如目录只读）时自动回退主 logger，绝不阻断安装。

import (
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	installOnce   sync.Once
	installLogger *zap.Logger
)

// installLogPath 安装日志文件路径（与主日志同目录）
func installLogPath() string {
	return filepath.Join(filepath.Dir(logFilePath()), `install.log`)
}

// Install 返回安装向导专用 logger（仅写文件，含 Debug 级明细）。
// 多次调用返回同一实例。
func Install() *zap.Logger {
	installOnce.Do(func() {
		w, err := NewRotatingFileWriter(installLogPath(), defaultRotateMaxSize)
		if err != nil {
			// 目录不可写等场景：回退主 logger，保证安装流程不中断
			installLogger = Logger
			return
		}
		installLogger = zap.New(
			zapcore.NewCore(
				zapcore.NewJSONEncoder(encoderConfig),
				w.WriteSyncer(),
				zap.NewAtomicLevelAt(zapcore.DebugLevel),
			),
			zap.AddCaller(),
			zap.AddCallerSkip(1),
			zap.AddStacktrace(zapcore.ErrorLevel),
		)
	})
	if installLogger == nil {
		return Logger
	}
	return installLogger
}

// SyncInstall 落盘安装日志
func SyncInstall() {
	if installLogger != nil {
		_ = installLogger.Sync()
	}
}
