// 图形验证码（mojocn/base64Captcha）。
package auth

import (
	"crypto/subtle"
	"errors"
	"image/color"
	"strings"

	"github.com/mojocn/base64Captcha"
)

// ErrCaptchaUnavailable 验证码生成/校验依赖不可用（存储或绘制驱动缺失）。
var ErrCaptchaUnavailable = errors.New(`验证码服务不可用`)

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

// NewCaptchaWithStore 使用指定存储创建验证码服务。
//
// 生产固定用 NewCaptcha；该构造器用于显式注入存储实现（测试、未来集中式
// 存储切换）。store 为 nil 时服务处于不可用状态，登录侧必须拒绝密码登录。
func NewCaptchaWithStore(store base64Captcha.Store) *Captcha {
	c := NewCaptcha()
	c.store = store
	return c
}

// Available 报告验证码服务是否具备生成与校验能力。
func (c *Captcha) Available() bool {
	return c != nil && c.store != nil && c.gen != nil
}

// Generate 生成验证码，返回 id 与 base64 图片数据。
func (c *Captcha) Generate() (id, b64 string, err error) {
	if !c.Available() {
		return ``, ``, ErrCaptchaUnavailable
	}
	capt := base64Captcha.NewCaptcha(c.gen, c.store)
	id, b64, _, err = capt.Generate()
	return
}

// VerifyResult 验证码校验结论。
//
// 登录失败时「没填」「已失效」「答错」对用户的处置完全不同：前两者只需换一张
// 图重试，后者才是输错。升级/重启会清空进程内存里的答案，此时旧页面提交的
// ID 根本查不到——笼统回一句「验证码错误」会让用户把图上正确的数字再敲一遍，
// 永远登不上，因此这里把结论透出给 handler 分流文案。
type VerifyResult int

const (
	// VerifyOK 校验通过
	VerifyOK VerifyResult = iota
	// VerifyNoCode 未填写验证码（或 ID 缺失）
	VerifyNoCode
	// VerifyExpired ID 不存在、已过期或已被消费（含服务重启后内存答案丢失）
	VerifyExpired
	// VerifyMismatch 答案与图片不符
	VerifyMismatch
	// VerifyUnavailable 验证码服务不可用（存储/驱动缺失）
	//
	// 登录侧必须把该结论映射为「拒绝密码登录」，不能降级为无验证码放行。
	VerifyUnavailable
)

// Verify 校验验证码；校验后即失效（一次性）。
//
// 保留布尔签名供既有调用方使用，结论细节走 VerifyDetail。
func (c *Captcha) Verify(id, answer string) bool {
	return c.VerifyDetail(id, answer) == VerifyOK
}

// VerifyDetail 校验验证码并给出结论；答案正确与否都会一次性消费该 ID。
//
// 未填写验证码时不消费：用户只是漏填，留着重试比强迫换图更友好。
// 答案比较走常数时间，避免按字节比较泄漏答案前缀。
func (c *Captcha) VerifyDetail(id, answer string) VerifyResult {
	if !c.Available() {
		return VerifyUnavailable
	}
	answer = strings.TrimSpace(answer)
	if strings.Compare(strings.TrimSpace(id), ``) == 0 || strings.Compare(answer, ``) == 0 {
		return VerifyNoCode
	}
	want := c.store.Get(id, true)
	if strings.Compare(want, ``) == 0 {
		return VerifyExpired
	}
	// 库内默认校验用 EqualFold（字符集换字母时大小写不敏感），这里保持同一口径
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(want)), []byte(strings.ToLower(answer))) != 1 {
		return VerifyMismatch
	}
	return VerifyOK
}
