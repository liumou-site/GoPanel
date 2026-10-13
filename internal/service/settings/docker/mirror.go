// mirror.go 镜像站设置：持久化于 KV（system.docker_image_mirror）+ 校验归一化。
//
// 与 daemon.json 的 registry-mirrors 是两件事，别混在一起：
//
//   - registry-mirrors 是**引擎级**的，改完要重启 Docker，且只对 Docker Hub 生效；
//   - 本设置只作用于**面板发起的拉取**（手动拉取、镜像更新、编排与容器创建），
//     改完立刻生效、不用重启引擎，也不影响用户手动敲的 docker pull。
//
// 存的是「主机[:端口]」而不是完整 URL：这个值最终要拼进镜像引用
// （`docker.1ms.run/library/nginx:1.27`），协议在这里没有任何位置可放。
package docker

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/settings/docker"

	kvrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"
)

const (
	imageMirrorKVKey  = `system.docker_image_mirror`
	imageMirrorKVType = `system`
	// MaxImageMirrorLen 镜像站地址允许的最大长度
	MaxImageMirrorLen = 200
)

var (
	imageMirrorMu     sync.RWMutex
	imageMirrorCache  *settingsdata.ImageMirrorSettings
	imageMirrorLoaded bool
)

// defaultImageMirrorSettings 默认配置：未配置镜像站（拉取直连）。
func defaultImageMirrorSettings() *settingsdata.ImageMirrorSettings {
	return &settingsdata.ImageMirrorSettings{Mirror: ``}
}

// ImageMirrorGet 读取镜像站配置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func ImageMirrorGet() settingsdata.ImageMirrorSettings {
	imageMirrorMu.RLock()
	cached, loaded := imageMirrorCache, imageMirrorLoaded
	imageMirrorMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	imageMirrorMu.Lock()
	defer imageMirrorMu.Unlock()
	if imageMirrorLoaded {
		if imageMirrorCache != nil {
			return *imageMirrorCache
		}
		return *defaultImageMirrorSettings()
	}
	imageMirrorCache = loadImageMirrorSettings()
	imageMirrorLoaded = true
	return *imageMirrorCache
}

// loadImageMirrorSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadImageMirrorSettings() *settingsdata.ImageMirrorSettings {
	raw, ok, err := kvrepo.New().GetValue(imageMirrorKVType, imageMirrorKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return defaultImageMirrorSettings()
	}
	cfg := defaultImageMirrorSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultImageMirrorSettings()
	}
	// 落盘值可能是历史写法（带协议），读回时同样归一化，保证内存里始终是
	// 「可直接拼接」的形态；归一化后为空说明整条不可用，按未配置处理。
	cfg.Mirror = NormalizeImageMirror(cfg.Mirror)
	return cfg
}

// ImageMirrorSave 保存镜像站地址（留空表示清除）并刷新内存缓存。
func ImageMirrorSave(raw string) (settingsdata.ImageMirrorSettings, error) {
	mirror, err := ValidateImageMirror(raw)
	if err != nil {
		return ImageMirrorGet(), err
	}
	cfg := &settingsdata.ImageMirrorSettings{Mirror: mirror, UpdatedAt: time.Now().Unix()}
	data, err := json.Marshal(cfg)
	if err != nil {
		return ImageMirrorGet(), err
	}
	if err = kvrepo.New().SetValue(imageMirrorKVType, imageMirrorKVKey, string(data), `json`); err != nil {
		return ImageMirrorGet(), err
	}
	imageMirrorMu.Lock()
	imageMirrorCache = cfg
	imageMirrorLoaded = true
	imageMirrorMu.Unlock()
	return *cfg, nil
}

// NormalizeImageMirror 归一化镜像站地址：去协议、去路径、去结尾斜杠，只留主机[:端口]。
//
// 用户多半是从浏览器地址栏复制来的（`https://docker.1ms.run/`），而镜像站要拼进
// 镜像引用里 —— 多一个冒号斜杠，拼出来的就是一个非法镜像名。所以这里统一做减法：
//
//	https://docker.1ms.run/       → docker.1ms.run
//	http://docker.1ms.run/v1/     → docker.1ms.run
//	//docker.1ms.run              → docker.1ms.run
//	docker.1ms.run:5000/         → docker.1ms.run:5000
//
// 带路径的输入（用户误把「某个仓库的浏览地址」粘进来）同样只取主机：
// 镜像站要的是入口主机，路径拼进镜像引用只会得到非法镜像名。
//
// 解析不出主机时返回空串（交由校验报错，而不是在这里抛解析细节）。
func NormalizeImageMirror(raw string) string {
	text := strings.TrimSpace(raw)
	if text == `` {
		return ``
	}
	// 协议相对写法先补 scheme，否则 URL 解析拿不到主机
	if strings.HasPrefix(text, `//`) {
		text = `https:` + text
	}
	// 无 scheme 时补一个占位：既让 URL 解析出主机，又不改变用户写的端口
	if !strings.Contains(text, `://`) {
		text = `http://` + text
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == `` {
		return ``
	}
	// 只认主机与端口：/v1、/library 这类路径不属于镜像站地址
	return strings.ToLower(parsed.Host)
}

// ValidateImageMirror 校验并归一化镜像站地址（留空表示不启用镜像站）。
func ValidateImageMirror(raw string) (string, error) {
	if strings.TrimSpace(raw) == `` {
		return ``, nil
	}
	if len(strings.TrimSpace(raw)) > MaxImageMirrorLen {
		return ``, fmt.Errorf(`镜像站地址过长（最多 %d 字符）`, MaxImageMirrorLen)
	}
	mirror := NormalizeImageMirror(raw)
	if mirror == `` {
		return ``, fmt.Errorf(`镜像站地址不合法（需如 docker.1ms.run 或 https://docker.1ms.run）: %s`, strings.TrimSpace(raw))
	}
	return mirror, nil
}
