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
