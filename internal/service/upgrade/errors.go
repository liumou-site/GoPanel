// errors.go 升级模块的错误定义。
package upgrade

import "errors"

var (
	// errVersionRequired 未提供版本号
	errVersionRequired = errors.New(`版本号不能为空`)
)
