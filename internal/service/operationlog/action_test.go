package operationlog

import (
	"strings"
	"testing"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
)

func TestInferAction(t *testing.T) {
	cases := []struct{ method, path, want string }{
		{`DELETE`, `/api/proxy/1`, ngingdata.OperationActionDelete},
		{`POST`, `/api/proxy/delete`, ngingdata.OperationActionDelete},
		{`PUT`, `/api/proxy/1`, ngingdata.OperationActionUpdate},
		{`PATCH`, `/api/cors`, ngingdata.OperationActionUpdate},
		{`POST`, `/api/upstream/update`, ngingdata.OperationActionUpdate},
		{`POST`, `/api/services/nginx/restart`, ngingdata.OperationActionUpdate},
		{`POST`, `/api/cron/add`, ngingdata.OperationActionCreate},
		{`POST`, `/api/manager/file/upload`, ngingdata.OperationActionCreate},
		{`POST`, `/api/cors/reset`, ngingdata.OperationActionCreate}, // 兜底：POST 视为执行动作
	}
	for _, c := range cases {
		if got := InferAction(c.method, c.path); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s %s 期望 %q，实际 %q", c.method, c.path, c.want, got)
		}
	}
}

func TestIsWriteMethod(t *testing.T) {
	for _, m := range []string{`POST`, `put`, `Patch`, `DELETE`} {
		if !IsWriteMethod(m) {
			t.Errorf("%s 应采集", m)
		}
	}
	for _, m := range []string{`GET`, `HEAD`, `OPTIONS`} {
		if IsWriteMethod(m) {
			t.Errorf("%s 不应采集", m)
		}
	}
}

func TestSkipPath(t *testing.T) {
	for _, p := range []string{`/api/auth/login`, `/api/auth/logout`, `/api/progress`,
		`/api/system/metrics`, `/api/bastion/ticket`} {
		if !SkipPath(p) {
			t.Errorf("%s 应跳过采集", p)
		}
	}
	for _, p := range []string{`/api/proxy`, `/api/operation-log`} {
		if SkipPath(p) {
			t.Errorf("%s 不应跳过", p)
		}
	}
}

func TestValidCategory(t *testing.T) {
	if !ValidCategory(``) {
		t.Error("空串应合法（不过滤）")
	}
	if ValidCategory(`nope`) {
		t.Error("未知分类应判非法")
	}
	for _, o := range CategoryOptions() {
		if !ValidCategory(o.Value) {
			t.Errorf("%s 应合法", o.Value)
		}
	}
}
