// default.go 面板自定义默认网站服务的读写（KV 持久化 + 进程内缓存）。
// 与 proxyserver.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 安装/运行检测与服务解析见 proxyserver.go。
package proxyserver

import (
	"errors"
	"strings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// CustomDefault 返回面板自定义的默认服务（空 = 未设置）。
func CustomDefault() string {
	mu.RLock()
	if cacheLoaded {
		v := cacheDefault
		mu.RUnlock()
		return v
	}
	mu.RUnlock()

	mu.Lock()
	defer mu.Unlock()
	if cacheLoaded {
		return cacheDefault
	}
	cacheDefault = readDefaultKV()
	cacheLoaded = true
	return cacheDefault
}

// SetDefault 设置默认服务（server 为空表示清除自定义，恢复自动检测）。
func SetDefault(server string) error {
	server = strings.ToLower(strings.TrimSpace(server))
	if strings.Compare(server, ``) != 0 && !supportedServer(server) {
		return errors.New(`不支持的默认服务类型`)
	}
	if err := kvrepo.New().SetValue(defaultServerKVType, defaultServerKVKey, server, `plain`); err != nil {
		return err
	}
	mu.Lock()
	cacheDefault = server
	cacheLoaded = true
	mu.Unlock()
	return nil
}

// readDefaultKV 从 KV 读取自定义默认服务。
func readDefaultKV() string {
	raw, ok, err := kvrepo.New().GetValue(defaultServerKVType, defaultServerKVKey)
	if err != nil || !ok {
		return ``
	}
	return strings.ToLower(strings.TrimSpace(raw))
}
