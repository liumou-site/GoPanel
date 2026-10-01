// Package user 当前登录用户域的数据结构定义。
//
// 四文件分块：
//   - Params.go    领域参数（无落库实体）
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
//   - model.go     包说明
//
// 字段 json tag 与前端 types/auth、AuthContext 的读取逻辑一一对应。
// handler / service / repository 直接引用本包类型（不使用别名）。
package user
