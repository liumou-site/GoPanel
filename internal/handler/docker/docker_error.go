// docker_error.go Docker 域的「业务错误 → HTTP 响应」翻译。
//
// 从 docker_network.go 等文件里抽出来，理由不是「文件会太长」，而是
// **同一类错误在创建 / 更新 / 删除 / 连接四条路径上都会出现**：分类只有一份，
// 提示才不会出现「创建时说 A、删除时说 B」的第二种口径。
//
// 与 proxyError（internal/handler/proxy）同构：service 层把底层报错翻译成
// 带业务错误码的错误，handler 层只负责「选一个合适的状态码 + 兜底文案」。
package docker

import (
	"errors"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/response"
	"github.com/gin-gonic/gin"
)

// infraError 把网络 / 卷类操作失败翻译为 HTTP 响应。
//
// action 是失败动作（如「创建网络」），用于兜底文案；用户文案一律优先取
// service 层给出的 message —— 它比 handler 更清楚「为什么失败」。
//
// 状态码的取舍：
//   - 资源不存在（网络 / 卷）→ 404（确实不在，前端可据此刷新列表）；
//   - 引擎不可用 → 503（服务依赖挂了，不是请求的错）；
//   - 其余（入参、冲突、被占用、地址池耗尽）→ 400：
//     这些都是「请求内容本身需要改」，用 409/422 更精细但对前端没有额外价值，
//     统一 400 反而让前端的错误分支简单。
func infraError(c *gin.Context, err error, action string) {
	var coded *berrors.Error
	if errors.As(err, &coded) {
		// 挂进 gin 错误链：response 层 logs 时会带出 detail（含引擎原文），
		// 而响应 message 用的是不带 cause 的 coded.Error()。
		// 用户看「为什么 + 怎么办」，日志留引擎原话 —— 两边都不丢。
		_ = c.Error(errors.New(coded.Detail()))
		switch coded.Code {
		case berrors.CodeDockerNetworkNotFound, berrors.CodeDockerVolumeNotFound:
			response.NotFound(c, coded.Error())
			return
		case berrors.CodeDockerDaemonUnavailable:
			response.Error(c, 503, coded.Error())
			return
		}
		response.BadRequest(c, coded.Error())
		return
	}
	// 未归类：多半是面板侧入参校验（fmt.Errorf 拼的中文），直接 400 说清楚；
	// 同时挂进错误链，让日志里有根因可查。
	_ = c.Error(err)
	response.BadRequest(c, action+`失败: `+err.Error())
}

// codedError 处理「带业务错误码的失败」：写日志详情并回一个 400。
//
// 与 networkError 的分工：networkError 是网络域专用的状态码映射（404/503），
// 本函数是通用兜底 —— 只要错误带了业务错误码就用它的文案，不再往前面拼
// 「创建容器失败: 」这类前缀（前缀会把码顶到句子中间，前端不好按前缀分支）。
//
// 返回 true 表示已响应，调用方应立即 return。
func codedError(c *gin.Context, err error) bool {
	var coded *berrors.Error
	if !errors.As(err, &coded) {
		return false
	}
	_ = c.Error(errors.New(coded.Detail()))
	response.BadRequest(c, coded.Error())
	return true
}
