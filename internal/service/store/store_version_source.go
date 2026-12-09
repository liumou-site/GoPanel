// store_version_source.go 版本取数口径的类型判定。
//
// 规则：容器（docker）应用只认镜像仓库实际 tag / 镜像摘要，源码仓库 Git tag
// 服务二进制与原生包应用。判定不了就按 Docker 处理：Docker 分支只走镜像，
// 最坏只是不提示升级，不会把错误的源码版本号写进镜像引用。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeVersionSourceType 本次版本取数的部署类型：binary / package 走源码仓库 tag，
// 其余按 Docker 口径（镜像 tag）。安装记录与声明需一致，避免旧记录带偏。
func storeVersionSourceType(app *storedata.App, spec *StoreAppSpec, installed *storedata.Installed) string {
	if spec == nil && app != nil {
		spec, _ = ParseStoreApp([]byte(app.Spec))
	}
	for _, typ := range []string{StoreTypeBinary, StoreTypePackage} {
		if installed != nil && strings.Compare(installed.Type, typ) == 0 && spec != nil && spec.HasType(typ) {
			return typ
		}
		if spec != nil && len(spec.Types) == 1 && strings.Compare(spec.Types[0], typ) == 0 {
			return typ
		}
	}
	return StoreTypeDocker
}
