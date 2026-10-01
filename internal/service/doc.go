// Package service 业务服务层。
//
// 职责边界：
//   - 不含 HTTP 语义（不 import gin、不读请求上下文）；
//   - 可独立单测；跨实体编排在此完成；
//   - 依赖注入 repository，不直接操作 model。
//
// TODO(阶段3)：从旧 backend/service 按域迁移。
package service
