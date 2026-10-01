package sysinfo

import (
	"os"
	"runtime"
)

// 本文件封装少量运行时/操作系统差异，便于单元测试替换。

// osHostname 读取主机名
var osHostname = os.Hostname

// archName 当前 CPU 架构（复用 Go 运行时信息，与二进制一致）
func archName() string {
	return runtime.GOARCH
}

// goVersion 运行时版本
func goVersion() string {
	return runtime.Version()
}
