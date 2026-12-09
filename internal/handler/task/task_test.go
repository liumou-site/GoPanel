package task

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

func TestTaskParam(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "task-42"}}
	c.Request = httptest.NewRequest("GET", "/x", nil)
	if got, ok := taskParam(c); !ok || strings.Compare(got, "task-42") != 0 {
		t.Fatalf("taskParam() = (%q,%v)，期望 (task-42,true)", got, ok)
	}

	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest("GET", "/x", nil)
	if _, ok := taskParam(c2); ok {
		t.Fatal("缺失 id 应返回 false")
	}
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("缺失 id 应写 400，实际 %d", w2.Code)
	}
}

func TestTaskError(t *testing.T) {
	if got := taskError(berrors.ErrNotFound); strings.Compare(got, "任务不存在，请刷新后重试") != 0 {
		t.Fatalf("ErrNotFound 应映射为友好提示，实际 %q", got)
	}
	wrapped := fmt.Errorf("ctx: %w", berrors.ErrNotFound)
	if got := taskError(wrapped); strings.Compare(got, "任务不存在，请刷新后重试") != 0 {
		t.Fatalf("包装的 ErrNotFound 应命中映射，实际 %q", got)
	}
	plain := errors.New("磁盘已满")
	if got := taskError(plain); strings.Compare(got, plain.Error()) != 0 {
		t.Fatalf("其它错误应透传原文，实际 %q", got)
	}
}
