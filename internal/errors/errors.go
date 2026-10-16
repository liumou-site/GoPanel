// Package errors 业务哨兵错误。
//
// 迁移自 backend/pkg/bizerror：repository 层负责把底层错误翻译为
// 哨兵错误，handler 层通过 errors.Is 判定并映射 HTTP 状态码。
package errors

import "errors"

var (
	// ErrNotFound 资源不存在。
	ErrNotFound = errors.New("资源不存在")
	// ErrConflict 资源冲突（唯一键重复等）。
	ErrConflict = errors.New("资源已存在")
	// ErrInvalidInput 入参不合法。
	ErrInvalidInput = errors.New("入参不合法")
	// ErrUnauthorized 凭据无效（令牌不存在 / 不匹配 / 已被消费且无对应节点）。
	ErrUnauthorized = errors.New("凭据无效")
	// ErrDomainConflict 域名端点冲突：同域名 + 同监听端口 + 同路径已存在代理。
	ErrDomainConflict = errors.New("域名端点已存在")
	// ErrUpstreamNotFound 站点绑定的上游组不存在（单上游模型：upstream_uuid 引用校验失败）。
	ErrUpstreamNotFound = errors.New("绑定的上游不存在")
)
