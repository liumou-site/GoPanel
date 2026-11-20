// desktop_setup_script_test.go 适配脚本下载端点：注册、原文直出、未知类型 404。
package desktop

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSetupScriptRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	New().RegisterSetup(engine.Group(`/desktop`))

	// 已知类型：原文直出 + 附件头（filename 与嵌入脚本名一致）
	for _, tc := range []struct{ kind, wantFile, wantPart string }{
		{kind: `x11`, wantFile: `desktop-setup-x11.sh`, wantPart: `x11vnc`},
		{kind: `wayland`, wantFile: `desktop-setup-wayland.sh`, wantPart: `wayvnc`},
	} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, `/desktop/setup/script/`+tc.kind, nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET script/%s = %d，期望 200", tc.kind, w.Code)
			continue
		}
		if ct := w.Header().Get(`Content-Type`); !strings.Contains(ct, `text/x-shellscript`) {
			t.Errorf("GET script/%s Content-Type = %q，期望 text/x-shellscript", tc.kind, ct)
		}
		if cd := w.Header().Get(`Content-Disposition`); !strings.Contains(cd, tc.wantFile) {
			t.Errorf("GET script/%s Content-Disposition = %q，未含文件名 %s", tc.kind, cd, tc.wantFile)
		}
		if body := w.Body.String(); !strings.HasPrefix(body, `#!`) || !strings.Contains(body, tc.wantPart) {
			t.Errorf("GET script/%s 响应体不像对应脚本（shebang / %s 缺失），前 80 字节: %.80q", tc.kind, tc.wantPart, body)
		}
	}

	// 未知类型：404（JSON 错误体，不直出任何脚本内容）
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, `/desktop/setup/script/gnome`, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("GET script/gnome = %d，期望 404", w.Code)
	}
}
