// Package auth 登录/入口域的数据结构定义。
//
// 四文件分块：
//   - Params.go    领域参数与枚举（无落库实体）
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
//   - model.go     包说明
//
// 字段 json tag 与前端 frontend/management/src/types/auth 严格一致。
// handler / service / repository 直接引用本包类型（不使用别名）。
package auth

// LoginEventParams 登录链路事件（成功 / 失败 / 拦截）的审计写入参数。
//
// 字段一一对应操作日志 Entry 的可变部分，handler 只填事件语义，
// 固定项（路径等）由 recorder 补。
type LoginEventParams struct {
	Category string // 事件分类：login / block
	Action   string // 具体动作：login、login_fail、block_lock 等
	Username string // 涉及账号，拦截类事件可能为空
	Status   int    // 结论状态码（由调用方传入，不读响应 Writer）
	Message  string // 人类可读的结论说明，不含口令与验证码
}
