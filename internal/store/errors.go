// errors.go store 包内的错误判断辅助。
package store

import "errors"

// errorsIs 包装 errors.Is，便于在 retryable 中保持单行可读性。
func errorsIs(err, target error) bool { return errors.Is(err, target) }
