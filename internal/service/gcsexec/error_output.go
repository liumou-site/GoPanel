// error_output.go 命令执行失败错误的统一输出拼接（避免只显示 exit status N）。
package gcsexec

import (
	"fmt"
	"strings"
)

// ErrorOutputMaxRunes 错误信息里附带命令输出的最大字符数（保留末尾，报错原因通常在尾部）。
const ErrorOutputMaxRunes = 300

// ErrorWithOutput 给命令执行失败的错误补充命令输出尾部；无输出时原样返回。
func ErrorWithOutput(err error, output string) error {
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(output)
	if strings.Compare(detail, ``) == 0 {
		return err
	}
	runes := []rune(detail)
	if len(runes) > ErrorOutputMaxRunes {
		detail = `…（前略）` + string(runes[len(runes)-ErrorOutputMaxRunes:])
	}
	return fmt.Errorf(`%w；命令输出:
%s`, err, detail)
}
