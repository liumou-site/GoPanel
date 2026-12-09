package bridge

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestRecordDesktopSessionParamsFields 记录桌面会话审计参数应能完整携带调用方数据。
func TestRecordDesktopSessionParamsFields(t *testing.T) {
	req, err := http.NewRequest(http.MethodPost, `/api/desktop/session`, nil)
	if err != nil {
		t.Fatalf(`构造请求失败: %v`, err)
	}
	params := RecordDesktopSessionParams{
		Request: req,
		UserID:  `u-1`,
		Message: `打开终端`,
		Status:  http.StatusOK,
		Cost:    150 * time.Millisecond,
	}
	if params.Request != req || strings.Compare(params.UserID, `u-1`) != 0 || strings.Compare(params.Message, `打开终端`) != 0 {
		t.Fatalf(`参数字段未按输入保留: %+v`, params)
	}
	if params.Status != http.StatusOK || params.Cost != 150*time.Millisecond {
		t.Fatalf(`状态或耗时不符合预期: %+v`, params)
	}
}
