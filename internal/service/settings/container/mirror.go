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
//
// 面板加速是一份**镜像池**（最多 MaxImageMirrorPool 个站点）：用户可自由增删，
// 并行竞速 / 串行兜底都按池内顺序工作；未手动配置时由「在线且免登录」的自动
// 站点组成（Custom=false）。
package container

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	imageMirrorKVKey  = `system.docker_image_mirror`
	imageMirrorKVType = `system`
	// MaxImageMirrorLen 镜像站地址允许的最大长度
	MaxImageMirrorLen = 200
	// MaxImageMirrorPool 面板加速镜像池的站点上限：池内每个站点都会被并行竞速
	// 或串行兜底尝试，再大只会增加连接数，收益很低。
	MaxImageMirrorPool = 3
	// imageMirrorReservedDirect 拉取覆盖参数中的「直连」哨兵值，不允许作为站点保存。
	imageMirrorReservedDirect = `none`
)

var (
	imageMirrorMu     sync.RWMutex
	imageMirrorCache  *settingsdata.ImageMirrorSettings
	imageMirrorLoaded bool
)

// defaultImageMirrorSettings 默认配置：未手动配置镜像池（使用自动站点池）。
func defaultImageMirrorSettings() *settingsdata.ImageMirrorSettings {
	return &settingsdata.ImageMirrorSettings{}
}

// ImageMirrorGet 读取镜像池配置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func ImageMirrorGet() settingsdata.ImageMirrorSettings {
	imageMirrorMu.RLock()
	cached, loaded := imageMirrorCache, imageMirrorLoaded
	imageMirrorMu.RUnlock()
	if loaded && cached != nil {
		return cloneImageMirrorSettings(cached)
	}
	imageMirrorMu.Lock()
	defer imageMirrorMu.Unlock()
	if imageMirrorLoaded {
		if imageMirrorCache != nil {
			return cloneImageMirrorSettings(imageMirrorCache)
		}
		return *defaultImageMirrorSettings()
	}
	imageMirrorCache = loadImageMirrorSettings()
	imageMirrorLoaded = true
	return cloneImageMirrorSettings(imageMirrorCache)
}

// cloneImageMirrorSettings 返回值拷贝（切片也要复制，避免调用方改写缓存）。
func cloneImageMirrorSettings(cfg *settingsdata.ImageMirrorSettings) settingsdata.ImageMirrorSettings {
	out := *cfg
	out.Mirrors = append([]string(nil), cfg.Mirrors...)
	return out
}

// loadImageMirrorSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadImageMirrorSettings() *settingsdata.ImageMirrorSettings {
	raw, ok, err := kvrepo.New().GetValue(imageMirrorKVType, imageMirrorKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultImageMirrorSettings()
	}
	cfg := defaultImageMirrorSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultImageMirrorSettings()
	}
	return cfg
}

// ImageMirrorSavePool 保存用户手动维护的镜像池（可为空 = 拉取直连）。
func ImageMirrorSavePool(mirrors []string) (settingsdata.ImageMirrorSettings, error) {
	normalized, err := NormalizeImageMirrorPool(mirrors)
	if err != nil {
		return ImageMirrorGet(), err
	}
	return saveImageMirrorSettings(normalized, true)
}

// ImageMirrorResetPool 恢复「在线且免登录」的自动站点池。
func ImageMirrorResetPool() (settingsdata.ImageMirrorSettings, error) {
	return saveImageMirrorSettings(nil, false)
}

// saveImageMirrorSettings 落库并刷新内存缓存。
func saveImageMirrorSettings(mirrors []string, custom bool) (settingsdata.ImageMirrorSettings, error) {
	cfg := &settingsdata.ImageMirrorSettings{
		Mirrors:   append([]string(nil), mirrors...),
		Custom:    custom,
		UpdatedAt: time.Now().Unix(),
	}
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
	return cloneImageMirrorSettings(cfg), nil
}

// NormalizeImageMirrorPool 校验并归一化镜像池：逐项只保留主机[:端口]，
// 拒绝空项之外的非法地址、重复站点与超限数量，避免用户以为加进去了实际没生效。
func NormalizeImageMirrorPool(items []string) ([]string, error) {
	filled := 0
	for _, raw := range items {
		if strings.Compare(strings.TrimSpace(raw), ``) != 0 {
			filled++
		}
	}
	if filled > MaxImageMirrorPool {
		return nil, fmt.Errorf(`镜像池最多 %d 个站点（收到 %d 个），请先移出其它站点`, MaxImageMirrorPool, filled)
	}
	out := make([]string, 0, filled)
	seen := make(map[string]struct{}, filled)
	for _, raw := range items {
		if strings.Compare(strings.TrimSpace(raw), ``) == 0 {
			continue
		}
		mirror, err := ValidateImageMirror(raw)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[mirror]; dup {
			return nil, fmt.Errorf(`镜像池存在重复站点：%s`, mirror)
		}
		seen[mirror] = struct{}{}
		out = append(out, mirror)
	}
	return out, nil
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
	if strings.Compare(text, ``) == 0 {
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
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return ``
	}
	// 只认主机与端口：/v1、/library 这类路径不属于镜像站地址
	return strings.ToLower(parsed.Host)
}

// ValidateImageMirror 校验并归一化镜像站地址（留空表示不启用镜像站）。
func ValidateImageMirror(raw string) (string, error) {
	if strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return ``, nil
	}
	if len(strings.TrimSpace(raw)) > MaxImageMirrorLen {
		return ``, fmt.Errorf(`镜像站地址过长（最多 %d 字符）`, MaxImageMirrorLen)
	}
	mirror := NormalizeImageMirror(raw)
	if strings.Compare(mirror, ``) == 0 {
		return ``, fmt.Errorf(`镜像站地址不合法（需如 docker.1ms.run 或 https://docker.1ms.run）: %s`, strings.TrimSpace(raw))
	}
	// none 是拉取覆盖参数里的「直连」哨兵值，不能当作镜像站保存
	if strings.Compare(mirror, imageMirrorReservedDirect) == 0 {
		return ``, fmt.Errorf(`镜像站地址不能使用保留值 %q`, mirror)
	}
	if err := validateImageMirrorHost(mirror); err != nil {
		return ``, err
	}
	return mirror, nil
}

// validateImageMirrorHost 校验归一化后的主机[:端口]：主机名逐段合法、端口在 1-65535。
func validateImageMirrorHost(hostPort string) error {
	parsed, err := url.Parse(`http://` + hostPort)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return fmt.Errorf(`镜像站地址不合法: %s`, hostPort)
	}
	host := parsed.Hostname()
	if strings.Compare(host, ``) == 0 {
		return fmt.Errorf(`镜像站地址缺少主机名: %s`, hostPort)
	}
	if ip := net.ParseIP(host); ip == nil {
		if len(host) > 253 {
			return fmt.Errorf(`镜像站主机名过长（最多 253 字符）: %s`, host)
		}
		for _, label := range strings.Split(host, `.`) {
			if strings.Compare(label, ``) == 0 || len(label) > 63 {
				return fmt.Errorf(`镜像站主机名不合法: %s`, host)
			}
			if strings.HasPrefix(label, `-`) || strings.HasSuffix(label, `-`) {
				return fmt.Errorf(`镜像站主机名不合法: %s`, host)
			}
			for _, r := range label {
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
					continue
				}
				return fmt.Errorf(`镜像站主机名不合法: %s`, host)
			}
		}
	}
	if port := parsed.Port(); strings.Compare(port, ``) != 0 {
		value, perr := strconv.Atoi(port)
		if perr != nil || value < 1 || value > 65535 {
			return fmt.Errorf(`镜像站端口不合法（需 1-65535）: %s`, hostPort)
		}
	}
	return nil
}
