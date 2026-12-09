// 版本与构建信息输出（自 main.go 拆分，保持启动编排文件行数受控）。
package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
)

// printVersionInfo 打印版本与构建信息。
//
// 首行保持纯版本号（脚本按行解析不破坏），其后附加构建信息：
// dev 通道版本号恒为 dev，构建日期 / 提交才是区分构建的键；
// 本地裸构建（未注入 ldflags）的占位值 unknown 不输出。
// 构建时间以本地时区展示（括号保留原始 UTC 值），避免与面板
// 本地时间显示相差时区小时数被误读为「时间对不上」。
// 版本输出走 stdout（非日志库）：脚本按行读取。
func printVersionInfo() {
	_, _ = fmt.Fprintln(os.Stdout, bootstrap.Version())
	if c := bootstrap.Commit(); strings.Compare(c, ``) != 0 && strings.Compare(c, `unknown`) != 0 {
		_, _ = fmt.Fprintln(os.Stdout, `提交: `+c)
	}
	if t := bootstrap.BuildTime(); strings.Compare(t, ``) != 0 && strings.Compare(t, `unknown`) != 0 {
		if at, err := time.Parse(time.RFC3339, t); err == nil {
			_, _ = fmt.Fprintln(os.Stdout, `构建时间: `+at.Local().Format(`2006-01-02 15:04:05 -0700`)+`（`+t+`）`)
		} else {
			_, _ = fmt.Fprintln(os.Stdout, `构建时间: `+t)
		}
	}
	if p := bootstrap.Package(); strings.Compare(p, ``) != 0 {
		_, _ = fmt.Fprintln(os.Stdout, `发行包: `+p)
	}
}
