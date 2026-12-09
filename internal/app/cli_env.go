// cli_env.go 环境变量读取工具（启动编排侧消费）。
//
// 历史背景：原从 cli.go 拆出；传参解析上移仓库根 main.go 后，
// looksLikeCommand 随解析层移至根包 cli_flags.go，本文件只保留
// 启动编排用到的环境变量工具（firstEnv / envBool）。
package app

import (
	"os"
	"strings"
)

// firstEnv 返回第一个非空环境变量的值。
func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); strings.Compare(value, "") != 0 {
			return value
		}
	}
	return ""
}

// envBool 判断环境变量是否为真值：1 / true / yes / on / y / t（不区分大小写）。
func envBool(key string) bool {
	return EnvBoolValue(os.Getenv(key))
}

// EnvBoolValue 解析真值字面量。
func EnvBoolValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on", "y", "t":
		return true
	}
	return false
}
