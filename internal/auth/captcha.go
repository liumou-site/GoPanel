// 图形验证码（mojocn/base64Captcha）。
package auth

import (
	"image/color"

	"github.com/mojocn/base64Captcha"
)

// Captcha 验证码服务：生成图片验证码并校验。
type Captcha struct {
	// store 验证码答案存储（默认内存，校验后即失效）
	store base64Captcha.Store
	// gen 验证码图片绘制驱动（字符型数字验证码）
	gen base64Captcha.Driver
}

// NewCaptcha 创建验证码服务（4 位数字验证码，默认内存存储）。
//
// 使用 DriverString 而非 DriverDigit：后者（base64Captcha v1.3.8）绘制时
// 不填充背景色，未覆盖像素为完全透明，在暗色主题登录页上会透出黑色底，
// 数字与噪点对比度极低而难以辨认；同时其 maxSkew 形变参数过大时数字会
// 被明显拉伸扭曲。这里改用字符驱动并显式指定白色实底，同时把噪声与线条
// 干扰控制在可读范围内，保证明暗主题下均清晰可辨。
func NewCaptcha() *Captcha {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	driver := base64Captcha.NewDriverString(
		80, 240, // 图片高、宽：前端按 2 倍图渲染为约 120x40
		12,                       // 噪声点数量（仅作轻度干扰，过多会淹没字符）
		0,                        // 不叠加干扰线（默认的正弦/黏液线过粗，会盖住字符）
		4,                        // 验证码位数
		base64Captcha.TxtNumbers, // 纯数字字符源，避免大小写歧义
		&white,                   // 白色实底，防止暗色主题穿透
		nil,                      // 字体存储为 nil 时使用内置字体
		nil,                      // 字体列表为空时使用内置默认字体
	).ConvertFonts()
	return &Captcha{store: base64Captcha.DefaultMemStore, gen: driver}
}

// Generate 生成验证码，返回 id 与 base64 图片数据。
func (c *Captcha) Generate() (id, b64 string, err error) {
	capt := base64Captcha.NewCaptcha(c.gen, c.store)
	id, b64, _, err = capt.Generate()
	return
}

// Verify 校验验证码；校验后即失效（一次性）。
func (c *Captcha) Verify(id, answer string) bool {
	return c.store.Verify(id, answer, true)
}
