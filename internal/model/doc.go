// Package model 数据模型层根包。
//
// 每个资源一个子包，子包内按四文件分块组织（禁止使用类型别名）：
//   - model.go     资源结构体（GORM 实体）与数据表名称，以及领域枚举/默认值/规范化逻辑
//   - Params.go    函数之间的内部传参（查询参数、回写参数、服务内部状态）
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
//
// 职责边界：
//   - 只放数据结构、表名、索引、枚举常量与纯领域方法；
//   - 不写业务逻辑、不 import handler/service/repository；
//   - 单文件不超过 250 行（超限按领域拆分）。
//
// 与旧实现的差异：原先「一个资源散在多个文件、多个资源挤在一个文件」，
// 现统一为「一资源一目录、一目录四文件」；类型名去掉冗余前缀
// （如 model.SshHostNode → ssh.Status、model.FirewallRule → firewall.Rule）。
package model
