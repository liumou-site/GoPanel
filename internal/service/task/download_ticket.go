// download_ticket.go 任务产物下载票据：浏览器原生下载无法携带 Authorization 头，
// 先由登录态接口签发短时效票据，再凭票据访问公开下载路由。
// 票据只对本进程有效，不写日志、不落库；有效期 2 分钟，允许同一票据多次
// 请求以兼容浏览器 Range 分段下载。
package task

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

const downloadTicketTTL = 2 * time.Minute

type downloadTicket struct {
	taskID  string
	expires time.Time
}

var (
	downloadTicketMu sync.Mutex
	downloadTickets  = map[string]downloadTicket{}
)

// IssueDownloadTicket 为任务签发下载票据，返回票据与过期 Unix 秒。
func IssueDownloadTicket(taskID string) (string, int64, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(downloadTicketTTL)

	downloadTicketMu.Lock()
	defer downloadTicketMu.Unlock()
	now := time.Now()
	for key, item := range downloadTickets {
		if now.After(item.expires) {
			delete(downloadTickets, key)
		}
	}
	downloadTickets[token] = downloadTicket{taskID: taskID, expires: expires}
	return token, expires.Unix(), nil
}

// ResolveDownloadTicket 校验票据并返回任务 ID；过期或不存在时失败。
func ResolveDownloadTicket(token string) (string, bool) {
	if strings.Compare(token, ``) == 0 {
		return ``, false
	}
	downloadTicketMu.Lock()
	defer downloadTicketMu.Unlock()
	item, ok := downloadTickets[token]
	if !ok || time.Now().After(item.expires) {
		delete(downloadTickets, token)
		return ``, false
	}
	return item.taskID, true
}
