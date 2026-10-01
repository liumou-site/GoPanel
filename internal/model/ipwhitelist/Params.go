// Package ipwhitelist IP 白名单域的数据结构定义。
//
// 四文件分块：
//   - Params.go    领域实体（条目视图）
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
//   - model.go     包说明
//
// handler / service / repository 直接引用本包类型（不使用别名）。
package ipwhitelist
