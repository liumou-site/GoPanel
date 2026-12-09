// 携带业务错误码的错误类型：`码 + 用户文案 + 原始原因` 三件套。
//
// 为什么不是「给每个错误码定义一个哨兵错误」：错误码是**对外契约**（要写进
// 文档、要被前端分支、要在日志里检索），哨兵是**对内判定**。两者的生命周期
// 不一样 —— 哨兵可以随重构消失，错误码不能。合成一个类型后：
//
//	errors.NewCode(CodeDockerIPv6Disabled, "daemon 未开启 ipv6，无法创建 IPv6 网络")
//
// 即可同时拿到「可 errors.Is 判定（同一错误码相等）/ 可 errors.As 取出码」
// 的双重能力，且原始原因用 %w 包在底层，日志里仍能看到 Docker 的原话。
package errors

import (
	"errors"
	"strings"
)

// Error 带业务错误码的错误。
//
// 约定：
//   - Message 是**给用户看的**，一句话说清「为什么 + 怎么办」；
//   - Cause 保留引擎原文，只进日志、不直接抛给用户（引擎的话对站长没有可操作性）。
type Error struct {
	// Code 业务错误码
	Code ErrorCode
	// Message 用户可见文案（为空时回退到错误码的默认描述）
	Message string
	// Cause 底层原因（可为 nil）
	Cause error
}

// Error 实现 error 接口，形如 `码: 用户文案`。
//
// **不含 Cause**，这是刻意的：Error() 的返回值会被 handler 原样拼进响应 message
// 递给用户，而引擎原文（「could not find an available, non-overlapping IPv6
// address pool...」）对站长没有可操作性 —— 本次要解决的正是「把引擎原话甩给
// 用户」这件事。原始原因仍挂在错误链上（Unwrap），日志与 errors.Is 都拿得到。
func (e *Error) Error() string {
	msg := e.Message
	if strings.Compare(msg, ``) == 0 {
		msg = e.Code.Describe()
	}
	return string(e.Code) + `: ` + msg
}

// Detail 返回带原始原因的完整描述，供**日志**使用（不进用户提示）。
//
// 与 Error() 的分工：Error() 给用户，Detail() 给排障的人。
func (e *Error) Detail() string {
	if e.Cause == nil {
		return e.Error()
	}
	return e.Error() + `: ` + e.Cause.Error()
}

// Unwrap 暴露底层原因，供 errors.Is / errors.As 沿链查找。
func (e *Error) Unwrap() error { return e.Cause }

// Is 让同错误码的错误彼此「相等」：`errors.Is(err, &Error{Code: X})` 可用。
//
// 这让调用方既能用 errors.As 取码，也能在 switch 里按码分支，
// 不必为每个错误码单独声明一个包级变量。
func (e *Error) Is(target error) bool {
	var other *Error
	if asCodedPlain(target, &other) && other != nil {
		return strings.Compare(string(other.Code), string(e.Code)) == 0
	}
	return false
}

// New 构造带错误码的错误（无底层原因）。
func New(code ErrorCode, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Wrap 构造带错误码的错误，保留底层原因（%w 语义）。
//
// message 传空串时使用错误码的默认描述。
func Wrap(code ErrorCode, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Cause: cause}
}

// asCoded 取出错误链上最近的 *Error（errors.As 的薄封装，避免各处重复写 cast）。
func asCoded(err error, target **Error) bool {
	return errors.As(err, target)
}

// asCodedPlain 判定 target 是否为 *Error（供 Is 使用，不做链式查找）。
func asCodedPlain(target error, out **Error) bool {
	e, ok := target.(*Error)
	if ok && out != nil {
		*out = e
	}
	return ok
}
