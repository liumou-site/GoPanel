// database_error.go 数据库域的「错误 → HTTP 响应」翻译。
//
// 数据库实例的创建前置校验分散在三处（容器形态 / 连接测试 / 宿主机服务探测），
// 过去它们各自往 handler 抛不同形状的错误，handler 只能统一 `500 + "创建实例
// 失败：" + err.Error()` —— 用户拿到的是「本机容器 xxx 不存在或 Docker 不可达」，
// 既看不出是容器的问题，也不知道该去容器页启动它。
//
// 本文件把这层收成一个函数：带业务错误码的错误用它的文案（service 层写得
// 更具体），状态码统一 400 —— 这些都是「你得先去把环境弄好」，不是服务端故障。
package database

import (
	"errors"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"github.com/gin-gonic/gin"
)

// respondDatabaseError 按错误类型回响应：带码的用码文案（400），其余走 500 兜底。
//
// fallback 是兜底文案（如「创建实例失败」），只在未归类时使用。
func respondDatabaseError(c *gin.Context, err error, fallback string) {
	var coded *berrors.Error
	if errors.As(err, &coded) {
		_ = c.Error(errors.New(coded.Detail())) // 日志留原始原因（不含敏感信息）
		response.BadRequest(c, coded.Error())
		return
	}
	_ = c.Error(err)
	response.ServerError(c, fallback+`：`+err.Error())
}
