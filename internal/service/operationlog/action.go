// 动作识别：从 HTTP 方法与路径推断「做了什么」。
//
// 只看方法与路径模板，不看请求体：审计需要的是「删了某个代理」这类
// 可读结论，而不是一份可能含密钥的载荷副本。路径取 gin 的路由模板
// （/api/proxy/:id），同一类操作的记录因此可以聚合统计。
package operationlog

import (
	"strings"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
)

// writeMethods 需要采集的面板写方法（GET/HEAD/OPTIONS 不记，避免把
// 列表刷新这类高频读操作写满库表）。
var writeMethods = map[string]struct{}{
	`POST`:   {},
	`PUT`:    {},
	`PATCH`:  {},
	`DELETE`: {},
}

// sensitivePaths 不采集的写接口（各自已在业务侧留痕或属于高频心跳）。
//
//   - /api/auth/login：登录链路由 handler 精确记录（成功/失败/验证码），
//     中间件再记一条就成了重复噪音；
//   - /api/progress、/api/system/*：轮询/心跳类接口。
var sensitivePaths = map[string]struct{}{
	`/api/auth/login`:   {},
	`/api/auth/logout`:  {},
	`/api/progress`:     {},
	`/api/auth/captcha`: {},
	`/api/auth/sm2-key`: {},
}

// IsWriteMethod 是否为需要采集的写方法。
func IsWriteMethod(method string) bool {
	_, ok := writeMethods[strings.ToUpper(method)]
	return ok
}

// SkipPath 该路径是否不采集（登录链路与轮询接口）。
func SkipPath(path string) bool {
	if _, ok := sensitivePaths[path]; ok {
		return true
	}
	// WebSocket 票据接口与系统信息流属于高频轮询，不进审计表
	return strings.HasPrefix(path, `/api/system/`) || strings.HasSuffix(path, `/ticket`)
}

// InferAction 由方法 + 路径推断动作标识。
//
// 判定顺序：删除 → 更新/启停 → 新增 → 其它写（兜底 create，因为绝大多数
// 面板接口用 POST 表达「执行动作」）。
func InferAction(method, path string) string {
	m := strings.ToUpper(method)
	lower := strings.ToLower(path)
	switch {
	case strings.Compare(m, `DELETE`) == 0 || strings.Contains(lower, `/delete`):
		return ngingdata.OperationActionDelete
	case strings.Contains(lower, `/update`) || strings.Contains(lower, `/enable`) ||
		strings.Contains(lower, `/disable`) || strings.Contains(lower, `/start`) ||
		strings.Contains(lower, `/stop`) || strings.Contains(lower, `/restart`) ||
		strings.Contains(lower, `/reload`):
		return ngingdata.OperationActionUpdate
	case strings.Contains(lower, `/add`) || strings.Contains(lower, `/create`) ||
		strings.Contains(lower, `/upload`) || strings.Contains(lower, `/import`):
		return ngingdata.OperationActionCreate
	case strings.Compare(m, `PUT`) == 0 || strings.Compare(m, `PATCH`) == 0:
		return ngingdata.OperationActionUpdate
	}
	return ngingdata.OperationActionCreate
}

// CategoryOptions 分类筛选项（值 + 中文名）。
func CategoryOptions() []operationlog.Option {
	return []operationlog.Option{
		{Value: ngingdata.OperationCategoryWrite, Label: `操作记录`},
		{Value: ngingdata.OperationCategoryLogin, Label: `登录事件`},
		{Value: ngingdata.OperationCategoryBlock, Label: `访问拦截`},
	}
}

// ActionOptions 动作筛选项（值 + 中文名）。
func ActionOptions() []operationlog.Option {
	return []operationlog.Option{
		{Value: ngingdata.OperationActionLogin, Label: `登录成功`},
		{Value: ngingdata.OperationActionLoginFail, Label: `登录失败`},
		{Value: ngingdata.OperationActionLogout, Label: `登出`},
		{Value: ngingdata.OperationActionCreate, Label: `新增/执行`},
		{Value: ngingdata.OperationActionUpdate, Label: `修改`},
		{Value: ngingdata.OperationActionDelete, Label: `删除`},
		{Value: ngingdata.OperationActionDesktopSession, Label: `远程桌面会话`},
		{Value: ngingdata.OperationActionBlockLock, Label: `锁定拦截`},
		{Value: ngingdata.OperationActionBlockEntry, Label: `安全入口拦截`},
		{Value: ngingdata.OperationActionBlockAuth, Label: `未登录拦截`},
		{Value: ngingdata.OperationActionBlockOther, Label: `其它拦截`},
	}
}

// ValidCategory 分类取值是否合法（空串表示不过滤，也算合法）。
func ValidCategory(v string) bool {
	if strings.Compare(v, ``) == 0 {
		return true
	}
	for _, o := range CategoryOptions() {
		if strings.Compare(o.Value, v) == 0 {
			return true
		}
	}
	return false
}
