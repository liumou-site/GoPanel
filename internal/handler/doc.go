// Package handler 提供 gin 路由处理函数。
//
// 职责边界：
//   - 按业务域拆目录（handler/upstream/、handler/host/ 等）；
//   - 一个文件一组相关处理函数，超过 250 行拆分为
//     list.go / detail.go / form.go / action.go；
//   - 只做参数解析、调用 service、输出响应，不写业务规则。
//
// TODO(阶段3)：从旧 application/handler 按域迁移。
package handler
