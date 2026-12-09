// watermark.go 堡垒机水印设置。
//
// 水印是纯前端渲染的「谁在什么时候连了哪台机」浮层：它不改变终端数据，
// 只在浏览器侧叠一层半透明文本，用于事后溯源的威慑与取证线索。
// 服务端只负责存开关与样式，并把终端标识下发给终端页。
package bastion

import "strings"

// 水印样式取值
const (
	// WatermarkStyleDiagonal 斜向密铺（默认）
	WatermarkStyleDiagonal = `diagonal`
	// WatermarkStyleTile 水平平铺
	WatermarkStyleTile = `tile`
)

// WatermarkSetting 水印设置（单行配置，读改写）。
type WatermarkSetting struct {
	Id       uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`           // 主键ID
	Enabled  bool   `gorm:"column:enabled" json:"enabled" xml:"enabled"`       // 是否启用终端水印
	Text     string `gorm:"column:text;size:255" json:"text" xml:"text"`       // 自定义文本（支持 {user}/{host}/{ip}/{time} 占位符）
	Opacity  int    `gorm:"column:opacity" json:"opacity" xml:"opacity"`       // 不透明度百分比（5-60）
	FontSize int    `gorm:"column:font_size" json:"font_size" xml:"font_size"` // 字号（10-32）
	Style    string `gorm:"column:style;size:20" json:"style" xml:"style"`     // diagonal / tile
	Created  uint   `gorm:"column:created" json:"created" xml:"created"`       // 创建时间（Unix 秒）
	Updated  uint   `gorm:"column:updated" json:"updated" xml:"updated"`       // 更新时间（Unix 秒）
}

// TableName 表名
func (WatermarkSetting) TableName() string { return `bastion_watermark` }

// 水印参数边界（越界一律回落默认值，不报错——这些是展示参数，不是业务规则）
const (
	WatermarkOpacityMin     = 5   // 不透明度下限
	WatermarkOpacityMax     = 60  // 不透明度上限
	WatermarkFontSizeMin    = 10  // 字号下限
	WatermarkFontSizeMax    = 32  // 字号上限
	WatermarkTextMaxLength  = 200 // 自定义文本长度上限
	WatermarkDefaultOpacity = 12  // 默认不透明度
	WatermarkDefaultSize    = 16  // 默认字号
)

// Normalize 规范化：文本去空白、越界参数回落默认值、样式白名单。
func (w *WatermarkSetting) Normalize() {
	w.Text = strings.TrimSpace(w.Text)
	if len(w.Text) > WatermarkTextMaxLength {
		w.Text = w.Text[:WatermarkTextMaxLength]
	}
	if w.Opacity < WatermarkOpacityMin || w.Opacity > WatermarkOpacityMax {
		w.Opacity = WatermarkDefaultOpacity
	}
	if w.FontSize < WatermarkFontSizeMin || w.FontSize > WatermarkFontSizeMax {
		w.FontSize = WatermarkDefaultSize
	}
	if !strings.EqualFold(w.Style, WatermarkStyleTile) && !strings.EqualFold(w.Style, WatermarkStyleDiagonal) {
		w.Style = WatermarkStyleDiagonal
	}
}

// DefaultWatermark 默认水印设置（首次读取时落库）。
func DefaultWatermark() *WatermarkSetting {
	return &WatermarkSetting{
		Enabled:  true,
		Text:     `{user} · {host} · {time}`,
		Opacity:  WatermarkDefaultOpacity,
		FontSize: WatermarkDefaultSize,
		Style:    WatermarkStyleDiagonal,
	}
}

// WatermarkRequest 水印设置写操作入参。
type WatermarkRequest struct {
	Enabled  bool   `json:"enabled"`   // 是否启用终端水印
	Text     string `json:"text"`      // 自定义文本（占位符 {user}/{host}/{ip}/{time}）
	Opacity  int    `json:"opacity"`   // 不透明度百分比（5-60）
	FontSize int    `json:"font_size"` // 字号（10-32）
	Style    string `json:"style"`     // diagonal / tile
}
