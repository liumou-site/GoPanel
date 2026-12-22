// error_output.go 命令执行失败错误的统一输出拼接（避免只显示 exit status N）。
package gcsexec

import (
	"fmt"
	"strings"
)

// ErrorWithOutput 给命令执行失败的错误补充完整命令输出；无输出时原样返回。
// 返回完整输出（不再截断），由调用方 / 任务响应结构自行承载与展示。
func ErrorWithOutput(err error, output string) error {
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(output)
	if strings.Compare(detail, ``) == 0 {
		return err
	}
	return fmt.Errorf(`%w；命令输出:
%s`, err, detail)
}
