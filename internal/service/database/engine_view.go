// engine_view.go 历史本机容器实例的引擎标签补全。
//
// 旧记录只保存容器名，没有 engine / engine_endpoint 字段。列表与监控读路径
// 按容器名解析一次归属引擎并短时缓存，避免页面显示「自动」；解析不写库，
// 真正的持久化发生在编辑保存或新建时，避免读路径覆盖并发更新。
package database

import (
	"strings"
	"sync"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// legacyEngineTTL 历史实例引擎解析缓存有效期；引擎切换后最多一分钟自动纠正。
const legacyEngineTTL = time.Minute

type legacyEngineEntry struct {
	target  containersvc.RuntimeTarget
	expires time.Time
}

var legacyEngineCache sync.Map // 容器名 → legacyEngineEntry

// fillLegacyEngineView 为历史本机容器实例补全视图引擎字段（不落库）。
func fillLegacyEngineView(item *database.Database) {
	if item == nil || !strings.EqualFold(item.From, database.FromLocal) {
		return
	}
	if strings.Compare(item.Engine, ``) != 0 && strings.Compare(item.EngineEndpoint, ``) != 0 {
		return
	}
	if entry, ok := legacyEngineCache.Load(item.Address); ok {
		if cached, ok := entry.(legacyEngineEntry); ok && time.Now().Before(cached.expires) {
			item.Engine, item.EngineOwner, item.EngineEndpoint = cached.target.Kind, cached.target.Owner, cached.target.Endpoint
			return
		}
	}
	target, err := containersvc.ResolveContainerTarget(item.Address)
	if err != nil {
		return
	}
	item.Engine, item.EngineOwner, item.EngineEndpoint = target.Kind, target.Owner, target.Endpoint
	legacyEngineCache.Store(item.Address, legacyEngineEntry{target: target, expires: time.Now().Add(legacyEngineTTL)})
}
