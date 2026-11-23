// store_version_source.go 版本取数口径的类型判定。
//
// 规则：容器（docker）应用只认镜像仓库实际 tag / 镜像摘要，源码仓库 Git tag
// 只服务二进制应用。更新检测、预览、执行不能直接用 storeInstalledType ——
// 后者在历史记录缺 Type 时会按 systemd 单元或应用主类型推断，双类型应用以
// Docker 形态安装、或残留 gopanel-* 单元时会被误判成 binary，进而拿源码
// 仓库 tag 当容器版本。判定不了就按 Docker 处理：Docker 分支只走镜像，
// 最坏只是不提示升级，不会把错误的源码版本号写进镜像引用。
package service

import storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

// storeVersionSourceType 本次版本取数的部署类型：只有「明确以 binary 安装」
// 或「应用唯一声明 binary」才走源码仓库 tag，其余一律 Docker 口径。
func storeVersionSourceType(app *storedata.App, spec *StoreAppSpec, installed *storedata.Installed) string {
	if spec == nil && app != nil {
		spec, _ = ParseStoreApp([]byte(app.Spec))
	}
	// 安装记录固化的 binary 类型必须与应用声明一致，避免旧记录把新形态应用带偏
	if installed != nil && installed.Type == StoreTypeBinary && spec != nil && spec.HasType(StoreTypeBinary) {
		return StoreTypeBinary
	}
	// 单类型二进制应用：历史记录缺 Type 时仍按源码 tag 取数
	if spec != nil && len(spec.Types) == 1 && spec.Types[0] == StoreTypeBinary {
		return StoreTypeBinary
	}
	return StoreTypeDocker
}
