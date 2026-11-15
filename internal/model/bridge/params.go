// Package bridge 定义桌面桥接服务的参数结构。
package bridge

import (
	"net/http"
	"time"
)

// RecordDesktopSessionParams 桌面会话审计参数。
type RecordDesktopSessionParams struct {
	Request *http.Request
	UserID  string
	Message string
	Status  int
	Cost    time.Duration
}
