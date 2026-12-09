// store_repo_official.go 官方商店（中心商店）的识别。
//
// 中心商店仓库源由面板首次启动时预置（见 store_repo_seed.go），其 KEY 固定为
// `official`。是否官方仓库只在服务端判断并输出布尔字段：中心商店的意义是
// 「默认给面板自己的应用开一条自定义网络通道」，前端与网关（同源 WAF）据此
// 决定是否注入网络策略——把判断下放到前端等于把口径交给客户端，服务端每次
// 都要信任客户端上报的「我来自官方商店」。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// OfficialStoreKey 官方商店仓库源的 KEY（index.toml 声明的 key，面板只读采用）
const OfficialStoreKey = `official`

// isOfficialStoreRepo 判断仓库源是否为中心商店。
// 先看落库标记（用户手动添加同名仓库时不带该标记），KEY 相符时同样认官方，
// 避免历史数据漏标导致官方应用失去自定义网络通道。
func isOfficialStoreRepo(repo *storedata.Repo) bool {
	if repo == nil {
		return false
	}
	return strings.Compare(repo.Official, `1`) == 0 || strings.Compare(repo.Key, OfficialStoreKey) == 0
}
