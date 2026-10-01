// Package middleware 提供自定义 gin 中间件。
//
// 职责边界：
//   - 一个中间件一个文件；
//   - 与业务无关的通用能力（登录校验、CSRF、CORS、IP 白名单、
//     安全入口）在此实现，注册到 server 装配处。
//
// 迁移自旧 backend/middleware（去 webcore route 注册壳，阶段 1/2）。
package middleware
