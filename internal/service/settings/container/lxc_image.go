// lxc_image.go LXC 镜像源设置：KV 持久化 + 地址归一化 + 连通性检测。
//
// 标准 LXC 的 download 模板通过 `--server <host/path>` 选择镜像站；模板内部
// 固定使用 HTTPS，因此保存时只接受 https://host/path（也允许用户省略协议）。
package container

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	lxcMirrorKVKey  = `system.lxc_image_mirror`
	lxcMirrorKVType = `system`
	// DefaultLXCMirror 默认使用山东大学镜像站：其 lxc-images 明确保证索引与
	// 内容一致；清华 TUNA 也提供该仓库，但历史上出现过索引与内容不同步。
	DefaultLXCMirror = `https://mirrors.sdu.edu.cn/lxc-images`
	// maxLXCMirrorLen 镜像站地址最大长度。
	maxLXCMirrorLen = 300
)

// LXCMirrorPresets 国内高校 / 教育网提供的 lxc-images 镜像站。
var LXCMirrorPresets = []settingsdata.LXCMirrorPreset{
	{Label: "山东大学", URL: DefaultLXCMirror, Note: "索引与内容一致性优先，推荐默认使用"},
	{Label: "清华大学 TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/lxc-images", Note: "国内访问快，镜像同步可能存在延迟"},
	{Label: "北京外国语大学", URL: "https://mirrors.bfsu.edu.cn/lxc-images", Note: "教育网镜像，支持 IPv4 / IPv6"},
	{Label: "教育网联合镜像（浙大）", URL: "https://mirrors.cernet.edu.cn/lxc-images", Note: "CERNET 联合镜像，按网络线路自动调度"},
}

// LXCMirrorGet 读取 LXC 镜像源设置；无 KV 记录时回退默认镜像站。
func LXCMirrorGet() settingsdata.LXCMirrorSettings {
	mirror, updated := loadLXCMirror()
	out := settingsdata.LXCMirrorSettings{
		Mirror:    mirror,
		Default:   DefaultLXCMirror,
		Presets:   append([]settingsdata.LXCMirrorPreset(nil), LXCMirrorPresets...),
		UpdatedAt: updated,
	}
	return out
}

// LXCMirrorSave 保存并归一化 LXC 镜像源地址。
func LXCMirrorSave(raw string) (settingsdata.LXCMirrorSettings, error) {
	mirror, err := NormalizeLXCMirror(raw)
	if err != nil {
		return LXCMirrorGet(), err
	}
	value := struct {
		Mirror    string `json:"mirror"`
		UpdatedAt int64  `json:"updated_at"`
	}{Mirror: mirror, UpdatedAt: time.Now().Unix()}
	data, err := json.Marshal(value)
	if err != nil {
		return LXCMirrorGet(), err
	}
	if err = kvrepo.New().SetValue(lxcMirrorKVType, lxcMirrorKVKey, string(data), `json`); err != nil {
		return LXCMirrorGet(), err
	}
	out := LXCMirrorGet()
	out.UpdatedAt = value.UpdatedAt
	return out, nil
}

// NormalizeLXCMirror 归一化镜像站地址：允许省略 https://，拒绝凭据、查询串、
// 片段与非 HTTPS 协议；返回带协议、无结尾斜杠的完整地址。
func NormalizeLXCMirror(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		text = DefaultLXCMirror
	}
	if len(text) > maxLXCMirrorLen {
		return ``, fmt.Errorf(`镜像站地址过长（最多 %d 字符）`, maxLXCMirrorLen)
	}
	if !strings.Contains(text, `://`) {
		text = `https://` + text
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 || parsed.User != nil {
		return ``, fmt.Errorf(`镜像站地址不合法（不接受用户名密码）: %s`, raw)
	}
	if !strings.EqualFold(parsed.Scheme, `https`) {
		return ``, fmt.Errorf(`LXC download 模板固定使用 HTTPS，请填写 https:// 地址: %s`, raw)
	}
	if strings.Compare(parsed.RawQuery, ``) != 0 || strings.Compare(parsed.Fragment, ``) != 0 {
		return ``, fmt.Errorf(`镜像站地址不能包含查询串或片段: %s`, raw)
	}
	path := strings.TrimRight(parsed.EscapedPath(), `/`)
	if strings.Compare(path, ``) == 0 || strings.Compare(path, `/`) == 0 {
		return ``, fmt.Errorf(`镜像站地址必须包含路径（如 /lxc-images）: %s`, raw)
	}
	return `https://` + parsed.Host + path, nil
}

// LXCMirrorServer 返回传给 lxc-create `--server` 的主机+路径（不带协议）。
func LXCMirrorServer(mirror string) string {
	normalized, err := NormalizeLXCMirror(mirror)
	if err != nil {
		normalized = DefaultLXCMirror
	}
	return strings.TrimPrefix(strings.TrimSuffix(normalized, `/`), `https://`)
}

// CheckLXCMirror 拉取镜像索引验证镜像站可用性，并返回索引中的镜像条数。
func CheckLXCMirror(ctx context.Context, mirror string) settingsdata.LXCMirrorCheckResult {
	normalized, err := NormalizeLXCMirror(mirror)
	if err != nil {
		return settingsdata.LXCMirrorCheckResult{Mirror: mirror, Message: err.Error()}
	}
	start := time.Now()
	count, err := fetchLXCMirrorIndex(ctx, normalized)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return settingsdata.LXCMirrorCheckResult{
			Mirror: normalized, LatencyMS: elapsed, Message: err.Error(),
		}
	}
	return settingsdata.LXCMirrorCheckResult{
		Reachable: true, Mirror: normalized, LatencyMS: elapsed, Images: count,
	}
}

// fetchLXCMirrorIndex 兼容镜像站的 index-system.7 / index-system 两种路径。
func fetchLXCMirrorIndex(ctx context.Context, mirror string) (int, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	for _, suffix := range []string{`/meta/1.0/index-system.7`, `/meta/1.0/index-system`} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirror+suffix, nil)
		if err != nil {
			return 0, err
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || readErr != nil {
			continue
		}
		count := 0
		for _, line := range strings.Split(string(body), "\n") {
			if strings.Count(line, `;`) >= 5 {
				count++
			}
		}
		return count, nil
	}
	return 0, fmt.Errorf(`镜像索引不可达（已尝试 index-system.7 / index-system）`)
}

// loadLXCMirror 从 KV 读取镜像站；解析失败回退默认值。
func loadLXCMirror() (string, int64) {
	raw, ok, err := kvrepo.New().GetValue(lxcMirrorKVType, lxcMirrorKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return DefaultLXCMirror, 0
	}
	var value struct {
		Mirror    string `json:"mirror"`
		UpdatedAt int64  `json:"updated_at"`
	}
	if json.Unmarshal([]byte(raw), &value) != nil {
		return DefaultLXCMirror, 0
	}
	normalized, err := NormalizeLXCMirror(value.Mirror)
	if err != nil {
		return DefaultLXCMirror, 0
	}
	return normalized, value.UpdatedAt
}
