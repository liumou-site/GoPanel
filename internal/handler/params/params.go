// Package params 路由参数解析（handler 层共用）。
//
// 为什么统一收口：此前 5 个 handler 各自手写 idOf/parseID，逐字符累加数字，
// 遇到 `12abc` 会静默解析成 12 —— 请求错 ID 却命中另一条资源（ISSUE #213）。
// 这里用 strconv.ParseUint 严格解析，失败即写 400 并返回 false，
// 调用方一律 `id, ok := params.ID(c, "id"); if !ok { return }`。
package params

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
)

// ID 解析路由/查询参数中的无符号整型 ID。
// 解析失败（缺失、非数字、含尾随字符、溢出）时写入 400 响应并返回 false。
func ID(c *gin.Context, name string) (uint, bool) {
	raw := c.Param(name)
	if strings.Compare(raw, ``) == 0 {
		raw = c.Query(name)
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		response.BadRequest(c, `参数错误：`+name+` 必须为整数`)
		return 0, false
	}
	return uint(n), true
}

// Uuid 解析路由/查询参数中的 UUID 字符串。
// 缺失或为空时写入 400 响应并返回 false（资源标识必填）。
func Uuid(c *gin.Context, name string) (string, bool) {
	raw := c.Param(name)
	if strings.Compare(raw, ``) == 0 {
		raw = c.Query(name)
	}
	if strings.Compare(raw, ``) == 0 {
		response.BadRequest(c, `参数错误：`+name+` 不能为空`)
		return ``, false
	}
	return raw, true
}

// Int 解析查询参数为 int（缺失或非法返回 defaultValue，不报错）。
// 用于 page / size 这类「非法即回退默认值」的分页参数。
func Int(c *gin.Context, name string, defaultValue int) int {
	raw := c.Query(name)
	if strings.Compare(raw, ``) == 0 {
		return defaultValue
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return defaultValue
	}
	return n
}

// UintPtr 解析可选的无符号整型参数为指针（缺失返回 nil）。
// 解析失败时写入 400 并返回 (nil,false)。
func UintPtr(c *gin.Context, name string) (*uint, bool) {
	raw := c.Query(name)
	if strings.Compare(raw, ``) == 0 {
		return nil, true
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		response.BadRequest(c, `参数错误：`+name+` 必须为整数`)
		return nil, false
	}
	v := uint(n)
	return &v, true
}
