// watermark.go 终端水印设置：读写配置 + 渲染终端页需要的标识串。
//
// 水印只在前端叠一层半透明文本，服务端不做像素级水印——录制的 .cast
// 回放里也没有水印，这是设计取舍：水印防的是「对着屏幕拍照外传」，
// 不是防录制文件本身外流（后者靠录制访问控制与保留策略）。
package bastion

import (
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	wmrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastionwatermark"

	"go.uber.org/zap"
)

// WatermarkGet 读取水印设置（不存在时落默认值）。
func WatermarkGet() (*bastiondata.WatermarkSetting, error) {
	m, err := wmrepo.New().GetOrCreate()
	if err != nil {
		logger.Warn(`读取终端水印设置失败，回落默认值`, zap.Error(err))
		return bastiondata.DefaultWatermark(), nil
	}
	m.Normalize()
	return m, nil
}

// WatermarkSave 保存水印设置。
func WatermarkSave(in *bastiondata.WatermarkRequest) (*bastiondata.WatermarkSetting, error) {
	if in == nil {
		return nil, ErrInvalidInput
	}
	repo := wmrepo.New()
	m, err := repo.GetOrCreate()
	if err != nil {
		return nil, err
	}
	m.Enabled = in.Enabled
	m.Text = in.Text
	m.Opacity = in.Opacity
	m.FontSize = in.FontSize
	m.Style = in.Style
	m.Normalize()
	if err := repo.Save(m); err != nil {
		return nil, err
	}
	logger.Info(`终端水印设置已更新`, zap.Bool(`enabled`, m.Enabled))
	return m, nil
}

// WatermarkView 终端页使用的水印视图（文本已按占位符渲染）。
type WatermarkView struct {
	Enabled  bool   `json:"enabled"`   // 是否启用
	Text     string `json:"text"`      // 渲染后的水印文本
	Opacity  int    `json:"opacity"`   // 不透明度百分比
	FontSize int    `json:"font_size"` // 字号
	Style    string `json:"style"`     // diagonal / tile
}

// WatermarkFor 按会话信息渲染水印（禁用时返回 nil，前端不做任何叠加）。
func WatermarkForSession(live *LiveSession) *WatermarkView {
	if live == nil {
		return nil
	}
	setting, err := WatermarkGet()
	if err != nil || setting == nil || !setting.Enabled {
		return nil
	}
	text := renderWatermarkText(setting.Text, live)
	if strings.Compare(text, ``) == 0 {
		return nil
	}
	return &WatermarkView{
		Enabled:  true,
		Text:     text,
		Opacity:  setting.Opacity,
		FontSize: setting.FontSize,
		Style:    setting.Style,
	}
}

// renderWatermarkText 替换占位符：{user} 面板操作者 / {host} 主机名 / {time} 时间。
func renderWatermarkText(tpl string, live *LiveSession) string {
	replacer := strings.NewReplacer(
		`{user}`, orDash(live.Account),
		`{host}`, orDash(live.HostName),
		`{ip}`, orDash(live.ClientIP),
		`{time}`, time.Now().Format(`2006-01-02 15:04:05`),
	)
	return strings.TrimSpace(replacer.Replace(tpl))
}

// orDash 空值回落为短横线（水印文本里空字段比「-」更难看）。
func orDash(v string) string {
	if strings.Compare(strings.TrimSpace(v), ``) == 0 {
		return `-`
	}
	return v
}
