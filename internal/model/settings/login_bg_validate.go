// login_bg_validate.go 登录背景配置的字段归一化与校验（纯领域逻辑，无 io 依赖）。
package settings

import (
	"fmt"
	"net/url"
	"path"
	"strings"
)

// 允许的图片扩展名（与 mime 推断保持一致，避免浏览器拿到 octet-stream 不渲染）。
var loginBgImageExts = map[string]string{
	`.png`:  `image/png`,
	`.jpg`:  `image/jpeg`,
	`.jpeg`: `image/jpeg`,
	`.webp`: `image/webp`,
	`.gif`:  `image/gif`,
	`.avif`: `image/avif`,
	`.bmp`:  `image/bmp`,
	`.svg`:  `image/svg+xml`,
}

// LoginBgImageContentType 依据文件名返回可用的图片 Content-Type；
// 不支持的扩展名返回空串（调用方据此拒绝上传）。
func LoginBgImageContentType(name string) string {
	return loginBgImageExts[strings.ToLower(path.Ext(strings.TrimSpace(name)))]
}

// NormalizeLoginBgSource 归一化来源标识，非法值回退 url。
func NormalizeLoginBgSource(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), LoginBgSourceUpload) {
		return LoginBgSourceUpload
	}
	return LoginBgSourceURL
}

// NormalizeLoginBgMask 收敛遮罩浓度到 0-100（默认 40：既能看清表单又保留壁纸观感）。
func NormalizeLoginBgMask(mask int) int {
	if mask < 0 {
		return 0
	}
	if mask > 100 {
		return 100
	}
	return mask
}

// ValidateLoginBgURL 校验外链地址：仅允许 http/https 与站内绝对路径。
//
// 拒绝 `javascript:` / `data:` 等协议（要写进 CSS url()，必须防注入），
// 也拒绝相对路径（登录页路由前缀变化后会指错地方）。
func ValidateLoginBgURL(raw string) (string, error) {
	target := strings.TrimSpace(raw)
	if strings.Compare(target, ``) == 0 {
		return ``, fmt.Errorf(`请填写背景图地址`)
	}
	if len(target) > loginBgMaxURLLen {
		return ``, fmt.Errorf(`背景图地址过长（上限 %d 字符）`, loginBgMaxURLLen)
	}
	if strings.HasPrefix(target, `/`) {
		// 站内绝对路径：//evil.com 这类协议相对地址必须排除
		if strings.HasPrefix(target, `//`) {
			return ``, fmt.Errorf(`背景图地址不合法：请使用 http(s) 或站内绝对路径`)
		}
		return target, nil
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return ``, fmt.Errorf(`背景图地址不合法：%v`, err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case `http`, `https`:
		if strings.Compare(parsed.Host, ``) == 0 {
			return ``, fmt.Errorf(`背景图地址不合法：缺少主机名`)
		}
		return parsed.String(), nil
	default:
		return ``, fmt.Errorf(`背景图地址不合法：仅支持 http/https 或站内绝对路径`)
	}
}

// loginBgMaxURLLen 外链地址长度上限（防超长字符串写进 KV 与 CSS）。
const loginBgMaxURLLen = 2048

// LoginBgImageURL 背景图的匿名访问地址（登录页与设置页共用）。
//
// 带 v 参数做缓存戳：换图后文件名变化已能绕开缓存，此处再兜一层，
// 避免同名覆盖（用户重复上传 cover.png）时浏览器仍用旧图。
func LoginBgImageURL(updatedAt int64) string {
	return fmt.Sprintf(`/api/auth/login-bg/image?v=%d`, updatedAt)
}
