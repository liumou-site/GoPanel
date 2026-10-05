//go:build !unix

// process_alive_other.go 非 Unix 平台（Windows 开发环境等）的存活探测兜底：
// 无 kill -0 语义，一律按存活处理（仅影响残留 PID 的告警精度，不影响功能）。
package app

// processAlive 非 Unix 平台无法低成本探测，统一返回 true。
func processAlive(pid int) bool {
	return pid > 0
}
