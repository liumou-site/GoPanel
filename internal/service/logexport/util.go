// util.go 本包的小工具（数字与体积格式化、时间戳、尾部读取）。
package logexport

import (
	"fmt"
	"strconv"
	"time"
)

// itoa 整数转字符串（避免在拼说明文本处反复引入 fmt）。
func itoa(v int) string { return strconv.Itoa(v) }

// humanSize 字节数转可读体积。
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), `KMGTPE`[exp])
}

// nowStamp 当前时间戳（文件名用，本地时区便于与面板日志时间对账）。
func nowStamp() string { return time.Now().Format(`20060102-150405`) }
