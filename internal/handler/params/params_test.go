package params

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func paramContext(t *testing.T, params gin.Params, query string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = params
	c.Request = httptest.NewRequest(http.MethodGet, "/api/test"+query, nil)
	return c, w
}

func TestID(t *testing.T) {
	cases := []struct {
		name    string
		params  gin.Params
		query   string
		want    uint
		wantOK  bool
		want400 bool
	}{
		{"路由参数", gin.Params{{Key: "id", Value: "42"}}, "", 42, true, false},
		{"回退查询参数", nil, "?id=7", 7, true, false},
		{"路由参数优先于查询参数", gin.Params{{Key: "id", Value: "42"}}, "?id=7", 42, true, false},
		{"尾随字符必须拒绝", gin.Params{{Key: "id", Value: "12abc"}}, "", 0, false, true},
		{"负数必须拒绝", gin.Params{{Key: "id", Value: "-1"}}, "", 0, false, true},
		{"缺失必须拒绝", nil, "", 0, false, true},
		{"溢出必须拒绝", gin.Params{{Key: "id", Value: "999999999999999999999999"}}, "", 0, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, w := paramContext(t, tc.params, tc.query)
			got, ok := ID(c, "id")
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("ID() = (%d,%v)，期望 (%d,%v)", got, ok, tc.want, tc.wantOK)
			}
			if tc.want400 && w.Code != http.StatusBadRequest {
				t.Fatalf("非法 ID 应写 400，实际 status=%d", w.Code)
			}
			if !tc.want400 && w.Code != http.StatusOK {
				t.Fatalf("合法 ID 不应写错误响应，实际 status=%d", w.Code)
			}
		})
	}
}

func TestUuid(t *testing.T) {
	c, _ := paramContext(t, gin.Params{{Key: "uuid", Value: "abc-123"}}, "")
	if got, ok := Uuid(c, "uuid"); !ok || strings.Compare(got, "abc-123") != 0 {
		t.Fatalf("Uuid() = (%q,%v)，期望 (abc-123,true)", got, ok)
	}

	c, w := paramContext(t, nil, "?uuid=from-query")
	if got, ok := Uuid(c, "uuid"); !ok || strings.Compare(got, "from-query") != 0 {
		t.Fatalf("Uuid() 应回退查询参数，实际 (%q,%v)", got, ok)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("合法 uuid 不应写错误响应，实际 %d", w.Code)
	}

	c, w = paramContext(t, nil, "")
	if _, ok := Uuid(c, "uuid"); ok {
		t.Fatal("缺失 uuid 应返回 false")
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺失 uuid 应写 400，实际 %d", w.Code)
	}
}

func TestInt(t *testing.T) {
	cases := []struct {
		query string
		want  int
	}{
		{"", 10},
		{"?page=3", 3},
		{"?page=abc", 10},
		{"?page=-2", -2},
	}
	for _, tc := range cases {
		c, _ := paramContext(t, nil, tc.query)
		if got := Int(c, "page", 10); got != tc.want {
			t.Errorf("Int(%q, 10) = %d，期望 %d", tc.query, got, tc.want)
		}
	}
}

func TestUintPtr(t *testing.T) {
	c, _ := paramContext(t, nil, "")
	if got, ok := UintPtr(c, "id"); !ok || got != nil {
		t.Fatalf("缺失应返回 (nil,true)，实际 (%v,%v)", got, ok)
	}

	c, _ = paramContext(t, nil, "?id=88")
	got, ok := UintPtr(c, "id")
	if !ok || got == nil || *got != 88 {
		t.Fatalf("合法值应返回指针 88，实际 (%v,%v)", got, ok)
	}

	c, w := paramContext(t, nil, "?id=xx")
	if got, ok := UintPtr(c, "id"); ok || got != nil {
		t.Fatalf("非法值应返回 (nil,false)，实际 (%v,%v)", got, ok)
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法值应写 400，实际 %d", w.Code)
	}
}
