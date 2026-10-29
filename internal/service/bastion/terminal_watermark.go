// terminal_watermark.go 终端建立时的水印标识下发（WS 文本帧）。
//
// 为什么要走 WS 而不是让前端再取一次接口：终端页是独立标签页，
// 用它自己的鉴权再拉一次水印配置会多一次往返，且可能与真正建立会话
// 的账号不是同一个（票据里已固化操作者）。这里在连接成功后立刻推一帧
// `{type:"watermark", ...}`，前端收到即叠加浮层，配置禁用则不推。
package bastion

import "encoding/json"

// watermarkFrame 水印下发帧
type watermarkFrame struct {
	Type     string `json:"type"`      // 固定为 watermark
	Enabled  bool   `json:"enabled"`   // 是否启用
	Text     string `json:"text"`      // 渲染后的水印文本
	Opacity  int    `json:"opacity"`   // 不透明度百分比
	FontSize int    `json:"font_size"` // 字号
	Style    string `json:"style"`     // diagonal / tile
}

// pushWatermark 向浏览器推送水印配置（禁用或无内容时静默跳过）。
//
// 注意：水印是**前端浮层**，录制文件里不含水印；推送失败不影响终端使用。
func pushWatermark(wsw *wsWriter, live *LiveSession) {
	view := WatermarkForSession(live)
	if view == nil || !view.Enabled {
		return
	}
	payload, err := json.Marshal(watermarkFrame{
		Type: `watermark`, Enabled: view.Enabled, Text: view.Text,
		Opacity: view.Opacity, FontSize: view.FontSize, Style: view.Style,
	})
	if err != nil {
		return
	}
	_ = wsw.writeText(payload)
}
