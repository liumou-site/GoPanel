package httperr

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"syscall"
	"testing"

	"net/http/httptest"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

func TestReasonSanitizesFilesystemPaths(t *testing.T) {
	cause := &fs.PathError{Op: "open", Path: "/opt/gopanel/data/ssl/a.key", Err: syscall.EACCES}
	got := Reason(cause)
	if !strings.Contains(got, "打开文件或目录失败") || !strings.Contains(got, "权限不足") {
		t.Fatalf("应保留动作与原因，实际 %q", got)
	}
	if strings.Contains(got, "/opt/gopanel") || strings.Contains(got, "a.key") {
		t.Fatalf("不应泄露实际路径，实际 %q", got)
	}
}

func TestReasonSanitizesGenericTextAndURL(t *testing.T) {
	cases := []struct {
		err  error
		want string
		deny string
	}{
		{errors.New(`read /etc/gopanel/config.yaml: invalid argument`), `invalid argument`, `/etc/gopanel`},
		{errors.New(`Get "https://example.com/api/v1/secret?token=x": boom`), `example.com`, `/api/v1/secret`},
		{errors.New(`Cannot connect to the Docker daemon at unix:///var/run/docker.sock`), `Docker 引擎不可达`, `docker.sock`},
		{context.DeadlineExceeded, `请求超时`, `/`},
	}
	for _, tc := range cases {
		got := Reason(tc.err)
		if !strings.Contains(got, tc.want) {
			t.Errorf("Reason(%v) = %q，应包含 %q", tc.err, got, tc.want)
		}
		if tc.deny != "" && strings.Contains(got, tc.deny) {
			t.Errorf("Reason(%v) = %q，不应包含 %q", tc.err, got, tc.deny)
		}
	}
}

func TestReasonCodedInternalKeepsMessageAndCause(t *testing.T) {
	cause := &fs.PathError{Op: "mkdir", Path: "/opt/gopanel/data/virus", Err: syscall.ENOSPC}
	err := berrors.Wrap(berrors.CodeInternal, `创建病毒库目录失败`, cause)
	got := Reason(err)
	if !strings.Contains(got, `创建病毒库目录失败`) || !strings.Contains(got, `磁盘空间不足`) {
		t.Fatalf("应同时包含动作与原因，实际 %q", got)
	}
	if strings.Contains(got, `/opt/gopanel`) {
		t.Fatalf("不应泄露实际路径，实际 %q", got)
	}
}

func TestFailureReturnsActionAndSanitizedReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	cause := &fs.PathError{Op: "write", Path: "/opt/gopanel/data/gopanel.db", Err: syscall.EROFS}
	Failure(c, `保存设置失败`, cause)
	if rec.Code != 500 {
		t.Fatalf("HTTP 状态 = %d，期望 500", rec.Code)
	}
	var body struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	if body.Code != 500 || !strings.Contains(body.Message, `保存设置失败`) || !strings.Contains(body.Message, `只读`) {
		t.Fatalf("响应 = %+v，应包含动作与只读原因", body)
	}
	if strings.Contains(body.Message, `/opt/gopanel`) || strings.Contains(body.Message, `gopanel.db`) {
		t.Fatalf("响应不应泄露路径: %q", body.Message)
	}
}
