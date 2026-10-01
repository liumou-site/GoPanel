// login_bg_errors.go 登录背景设置的错误文案（handler 直接透出给用户）。
package settings

import "errors"

var (
	// errLoginBgNoURL 外链模式但没给地址
	errLoginBgNoURL = errors.New(`请填写背景图地址（http/https 或站内绝对路径）`)
	// errLoginBgNoImage 启用时配置里没有可用的图片
	errLoginBgNoImage = errors.New(`请先上传背景图或填写图片地址，再启用登录背景`)
	// errLoginBgNoUpload 选择了「本地上传」但还没上传过文件
	errLoginBgNoUpload = errors.New(`请先上传背景图文件`)
)
