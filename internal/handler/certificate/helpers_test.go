package certificate

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
)

func TestSplitDomains(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"a.com,b.com", []string{"a.com", "b.com"}},
		{"a.com; b.com\nc.com\td.com", []string{"a.com", "b.com", "c.com", "d.com"}},
		{" , ; \n ", []string{}},
	}
	for _, tc := range cases {
		if got := splitDomains(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitDomains(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

func TestCertError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{sslsvc.ErrNotFound, "证书不存在，请刷新后重试"},
		{sslsvc.ErrConflict, "证书名称已存在"},
		{sslsvc.ErrInUse, "该证书已被反向代理站点引用，请先解除引用"},
		{sslsvc.ErrInvalidInput, "参数不合法（名称与至少一个域名必填，密钥位数支持 2048/3072/4096）"},
	}
	for _, tc := range cases {
		if got := certError(tc.err); strings.Compare(got, tc.want) != 0 {
			t.Errorf("certError(%v) = %q，期望 %q", tc.err, got, tc.want)
		}
	}
	// errors.Is 包装后仍应命中映射
	wrapped := errors.Join(errors.New("ctx"), sslsvc.ErrNotFound)
	if got := certError(wrapped); strings.Compare(got, "证书不存在，请刷新后重试") != 0 {
		t.Errorf("包装错误应命中映射，实际 %q", got)
	}
	wrappedInvalid := fmt.Errorf(`%w: 手工导入的证书不支持面板续期`, sslsvc.ErrInvalidInput)
	if got := certError(wrappedInvalid); strings.Compare(got, wrappedInvalid.Error()) != 0 {
		t.Errorf("包装的入参错误应透传具体原因，实际 %q", got)
	}
	plain := errors.New("原始错误")
	if got := certError(plain); strings.Compare(got, plain.Error()) != 0 {
		t.Errorf("未知错误应透传原文，实际 %q", got)
	}
}

func TestRespondCertFailurePreservesActualReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	cause := errors.New(`open /opt/gopanel/data/ssl/keys/a.key: permission denied`)
	respondCertFailure(c, `签发证书失败`, cause)
	if rec.Code != 500 {
		t.Fatalf(`应返回 500，实际 %d`, rec.Code)
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf(`响应不是 JSON: %v`, err)
	}
	if !strings.Contains(body.Message, `签发证书失败`) || !strings.Contains(body.Message, `权限不足`) {
		t.Fatalf(`应返回可定位的具体失败原因，实际 %q`, body.Message)
	}
	if strings.Contains(body.Message, `/opt/gopanel`) || strings.Contains(body.Message, `a.key`) {
		t.Fatalf(`不应向客户端泄露实际磁盘路径，实际 %q`, body.Message)
	}
}
