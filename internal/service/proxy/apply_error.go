// apply_error.go 站点写盘失败的阶段化业务错误包装。
package proxy

import (
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// siteApplyFailed 把落盘失败转成带业务码的阶段化错误：用户只看到「哪个目标、
// 哪个阶段失败」，底层引擎原文仍挂在错误链上，由 handler 按 request_id 写日志。
func siteApplyFailed(message, targetKey string, err error) error {
	summary := strings.TrimSpace(err.Error())
	if idx := strings.Index(summary, `: `); idx > 0 {
		summary = summary[:idx]
	}
	summary = strings.ReplaceAll(summary, "\n", ` `)
	runes := []rune(summary)
	if len(runes) > 120 {
		summary = string(runes[:120]) + `…`
	}
	return berrors.Wrap(berrors.CodeSiteApplyFailed,
		fmt.Sprintf(`%s（目标 %s）：%s`, message, targetKey, summary), err)
}
