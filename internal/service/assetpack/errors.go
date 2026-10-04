// errors.go 资产包服务错误。
package assetpack

import "errors"

// ErrInvalidPackage 资产包格式非法。
var ErrInvalidPackage = errors.New(`非法的资产包：kind 不匹配`)
