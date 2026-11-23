// store_version_tag_cache.go 版本 tag 缓存的全局失效入口。
package service

// InvalidateVersionTagCache 清空全部版本列表缓存（成功与失败条目一并清除）。
// 镜像站切换后调用：Docker Hub 的 tag 取数按「镜像站优先」编排，旧缓存对应
// 切换前的链路，不清掉会让安装向导在 TTL 内继续展示旧镜像源的取数结果。
func InvalidateVersionTagCache() {
	storeTagCache.Range(func(key, _ any) bool {
		storeTagCache.Delete(key)
		return true
	})
}
