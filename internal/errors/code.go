// 业务错误码：给「用户看得懂、前端能分支处理」的错误一个稳定编号。
//
// 与 errors.go 的哨兵错误互补，不是替代：
//   - 哨兵（ErrNotFound 等）用于**同进程内**判定「这是哪一类问题」，
//     handler 靠 errors.Is 映射 HTTP 状态码；
//   - 错误码用于**跨进程**（接口返回给前端、日志检索、用户报障），
//     让「创建网络失败」这句话背后有一个可检索、可写进文档的编号。
//
// 编号规则：`<域>.<场景>.<原因>`，全大写下划线分段，域内按需扩展。
// 只为「用户能自救」的错误发码 —— 引擎内部异常统一归到 `.INTERNAL`，
// 不必给每种底层报错编一个号。
package errors

// ErrorCode 业务错误码（字符串形式，前端按前缀分支）。
type ErrorCode string

const (
	// ── 通用 ────────────────────────────────────────────────
	// CodeInternal 未归类的内部错误（引擎报错、IO 失败等兜底）。
	CodeInternal ErrorCode = `GOPANEL.INTERNAL`
	// CodeInvalidInput 入参不合法（面板侧校验已拦下）。
	CodeInvalidInput ErrorCode = `GOPANEL.INVALID_INPUT`

	// ── Docker 网络 ─────────────────────────────────────────
	// CodeDockerIPv6Disabled daemon 未开启 IPv6，建 IPv6 网络无从谈起。
	CodeDockerIPv6Disabled ErrorCode = `DOCKER.NETWORK.IPV6_DISABLED`
	// CodeDockerIPv6PoolExhausted 默认 IPv6 地址池已无可用、互不重叠的网段。
	CodeDockerIPv6PoolExhausted ErrorCode = `DOCKER.NETWORK.IPV6_POOL_EXHAUSTED`
	// CodeDockerSubnetOverlap 子网与已有网络重叠。
	CodeDockerSubnetOverlap ErrorCode = `DOCKER.NETWORK.SUBNET_OVERLAP`
	// CodeDockerSubnetInvalid 子网 / 网关不合法。
	CodeDockerSubnetInvalid ErrorCode = `DOCKER.NETWORK.SUBNET_INVALID`
	// CodeDockerNetworkNameConflict 网络名已存在。
	CodeDockerNetworkNameConflict ErrorCode = `DOCKER.NETWORK.NAME_CONFLICT`
	// CodeDockerNetworkInUse 网络正被容器使用，需先断开。
	CodeDockerNetworkInUse ErrorCode = `DOCKER.NETWORK.IN_USE`
	// CodeDockerNetworkNotFound 网络不存在。
	CodeDockerNetworkNotFound ErrorCode = `DOCKER.NETWORK.NOT_FOUND`
	// CodeDockerNetworkRecreateFailed 网络已删除但重建失败（更新路径专用）。
	CodeDockerNetworkRecreateFailed ErrorCode = `DOCKER.NETWORK.RECREATE_FAILED`
	// CodeDockerDaemonUnavailable Docker 引擎不可用（未运行 / socket 连不上）。
	CodeDockerDaemonUnavailable ErrorCode = `DOCKER.DAEMON.UNAVAILABLE`
)

// codeDescriptions 错误码的默认中文描述（用户可见的兜底文案）。
//
// 有它才能在「service 没给出更具体的话」时仍然返回一句人话，
// 而不是把错误码裸奔给用户看。
var codeDescriptions = map[ErrorCode]string{
	CodeInternal:                    `服务内部错误，请查看日志或联系管理员`,
	CodeInvalidInput:                `参数不合法`,
	CodeDockerIPv6Disabled:          `Docker 未启用 IPv6，请先在 Docker 配置中开启并重启 Docker`,
	CodeDockerIPv6PoolExhausted:     `Docker 的默认 IPv6 地址池已无可用网段，请显式指定 IPv6 子网，或在 Docker 配置中设置 IPv6 地址池`,
	CodeDockerSubnetOverlap:         `子网与已有网络重叠，请换一个网段`,
	CodeDockerSubnetInvalid:         `子网或网关不合法`,
	CodeDockerNetworkNameConflict:   `网络名已存在`,
	CodeDockerNetworkInUse:          `网络正在被容器使用，请先断开网络内所有容器`,
	CodeDockerNetworkNotFound:       `网络不存在，请刷新后重试`,
	CodeDockerNetworkRecreateFailed: `网络已删除但重建失败，请按原配置重新创建`,
	CodeDockerDaemonUnavailable:     `Docker 引擎不可用，请确认 Docker 已启动且 socket 可访问`,
}

// Describe 返回错误码的默认中文描述；未登记的错误码回退到码本身，
// 便于「新加了码却忘了写描述」在界面上立刻暴露出来。
func (code ErrorCode) Describe() string {
	if desc, ok := codeDescriptions[code]; ok {
		return desc
	}
	return string(code)
}

// CodeOf 取错误链上最近的业务错误码；未归类时返回 CodeInternal。
func CodeOf(err error) ErrorCode {
	if err == nil {
		return ``
	}
	var coded *Error
	if asCoded(err, &coded) && coded.Code != `` {
		return coded.Code
	}
	return CodeInternal
}
