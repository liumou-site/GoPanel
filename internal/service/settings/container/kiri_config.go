// kiri_config.go Kiri 引擎自身配置的读写（daemon 服务 HOME 下的 ~/.kiri/daemon.json）。
//
// Kiri 不读取 Docker 的 /etc/docker/daemon.json，Docker Engine API 也不能改 Kiri 设置；
// 面板只管理 registry-mirrors 与 insecure-registries 两个字段，其余字段原样保留。
// Kiri 对该文件做热加载，保存后无需重启服务。
package container

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"go.uber.org/zap"
)

const (
	kiriConfigRel          = `.kiri/daemon.json`
	kiriSystemdUnit        = `/lib/systemd/system/kiri.service`
	kiriDaemonHome         = `/var/lib/kiri-daemon`
	kiriMaxMirrors         = 16
	kiriMaxInsecure        = 256
	kiriConfigBackupSuffix = `.gopanel.bak`
)

// kiriConfigWriteMu 串行化 Kiri 配置文件的「读-改-写」：面板保存与拉取失败
// 自动追加跳转主机可能并发，后写覆盖前写会丢掉刚加入的不安全仓库。
var kiriConfigWriteMu sync.Mutex

// KiriConfigPath 返回 Kiri daemon 实际使用的配置路径：
// systemd 安装的服务 HOME 为 /var/lib/kiri-daemon，用户态启动则取当前用户 HOME。
func KiriConfigPath() string {
	unit, err := os.ReadFile(kiriSystemdUnit) // #nosec G304 -- 固定系统单元路径，只读
	if err == nil && strings.Contains(string(unit), kiriDaemonHome) {
		return filepath.Join(kiriDaemonHome, kiriConfigRel)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.Compare(strings.TrimSpace(home), ``) == 0 {
		return filepath.Join(kiriDaemonHome, kiriConfigRel)
	}
	return filepath.Join(home, kiriConfigRel)
}

// KiriConfigGet 读取面板管理的 Kiri 配置项；文件不存在时返回空列表。
func KiriConfigGet() (settingsdata.KiriConfig, error) {
	cfg, err := kiriConfigGetAt(KiriConfigPath())
	cfg.SecurityPolicy = KiriSecurityPolicyGet()
	return cfg, err
}

// kiriConfigGetAt 从指定路径读取（便于单测注入临时目录）。
func kiriConfigGetAt(path string) (settingsdata.KiriConfig, error) {
	raw, err := readKiriConfigMap(path)
	if err != nil {
		return settingsdata.KiriConfig{Path: path}, err
	}
	return settingsdata.KiriConfig{
		RegistryMirrors:    kiriStringList(raw[`registry-mirrors`]),
		InsecureRegistries: kiriStringList(raw[`insecure-registries`]),
		Path:               path,
	}, nil
}

// KiriConfigSave 校验并写入 Kiri 配置，写前备份、同目录临时文件原子替换。
// 安全策略单独存面板 KV：留空沿用当前策略，兼容旧调用方。
func KiriConfigSave(req settingsdata.SaveKiriConfigRequest) (settingsdata.KiriConfig, error) {
	mirrors, err := validateKiriList(req.RegistryMirrors, kiriMaxMirrors, `镜像源`)
	if err != nil {
		return settingsdata.KiriConfig{Path: KiriConfigPath()}, err
	}
	insecure, err := validateKiriList(req.InsecureRegistries, kiriMaxInsecure, `不安全仓库`)
	if err != nil {
		return settingsdata.KiriConfig{Path: KiriConfigPath()}, err
	}
	policy := KiriSecurityPolicyGet()
	if strings.Compare(strings.TrimSpace(req.SecurityPolicy), ``) != 0 {
		policy, err = ValidateKiriSecurityPolicy(req.SecurityPolicy)
		if err != nil {
			return settingsdata.KiriConfig{Path: KiriConfigPath()}, err
		}
	}
	kiriConfigWriteMu.Lock()
	cfg, err := kiriConfigSaveAt(KiriConfigPath(), mirrors, insecure)
	kiriConfigWriteMu.Unlock()
	if err != nil {
		return cfg, err
	}
	if _, serr := KiriSecurityPolicySave(policy); serr != nil {
		cfg.SecurityPolicy = policy
		return cfg, fmt.Errorf(`保存 Kiri 安全策略失败: %w`, serr)
	}
	cfg.SecurityPolicy = policy
	return cfg, nil
}

// KiriAllowInsecureHost 把 HTTPS→HTTP 跳转主机追加到 insecure-registries。
// 已存在时不重复写入；返回 added 表示是否真的修改了配置。
func KiriAllowInsecureHost(host string) (bool, settingsdata.KiriConfig, error) {
	return kiriAllowInsecureHostAt(KiriConfigPath(), host)
}

// kiriAllowInsecureHostAt 指定配置路径的追加实现（单测注入临时目录）。
// 读-改-写整体持锁，避免与面板「保存」并发时互相覆盖。
func kiriAllowInsecureHostAt(path, host string) (bool, settingsdata.KiriConfig, error) {
	host = strings.TrimSpace(host)
	if err := validateKiriEntry(host); err != nil {
		return false, settingsdata.KiriConfig{Path: path}, fmt.Errorf(`跳转主机不合法: %w`, err)
	}
	kiriConfigWriteMu.Lock()
	defer kiriConfigWriteMu.Unlock()
	cfg, err := kiriConfigGetAt(path)
	if err != nil {
		return false, cfg, err
	}
	for _, item := range cfg.InsecureRegistries {
		if strings.EqualFold(item, host) {
			cfg.SecurityPolicy = KiriSecurityPolicyGet()
			return false, cfg, nil
		}
	}
	if len(cfg.InsecureRegistries) >= kiriMaxInsecure {
		return false, cfg, fmt.Errorf(`不安全仓库最多 %d 条，无法自动放行跳转主机 %s`, kiriMaxInsecure, host)
	}
	insecure := append(append([]string(nil), cfg.InsecureRegistries...), host)
	saved, err := kiriConfigSaveAt(path, cfg.RegistryMirrors, insecure)
	if err != nil {
		return false, saved, err
	}
	saved.SecurityPolicy = KiriSecurityPolicyGet()
	logger.Info(`Kiri 兼容策略自动放行跳转主机`,
		zap.String(`host`, host), zap.String(`path`, path))
	return true, saved, nil
}

// kiriConfigSaveAt 写入指定路径并保留其它字段（便于单测注入临时目录）。
func kiriConfigSaveAt(path string, mirrors, insecure []string) (settingsdata.KiriConfig, error) {
	raw, err := readKiriConfigMap(path)
	if err != nil {
		return settingsdata.KiriConfig{Path: path}, err
	}
	raw[`registry-mirrors`] = mustKiriRaw(mirrors)
	raw[`insecure-registries`] = mustKiriRaw(insecure)
	if err = writeKiriConfigMap(path, raw); err != nil {
		return settingsdata.KiriConfig{Path: path}, err
	}
	logger.Info(`Kiri 引擎配置已保存（自动热加载）`,
		zap.String(`path`, path), zap.Int(`mirrors`, len(mirrors)), zap.Int(`insecure`, len(insecure)))
	return settingsdata.KiriConfig{
		RegistryMirrors: mirrors, InsecureRegistries: insecure, Path: path,
	}, nil
}

// readKiriConfigMap 读取配置 JSON；不存在的空文件视为空配置。
func readKiriConfigMap(path string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- 路径由 KiriConfigPath 固定生成
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]json.RawMessage{}, nil
		}
		return nil, fmt.Errorf(`读取 Kiri 配置失败: %w`, err)
	}
	raw := map[string]json.RawMessage{}
	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf(`kiri 配置不是合法 JSON: %w`, err)
	}
	return raw, nil
}

// writeKiriConfigMap 备份旧文件后原子替换，新文件权限 0600（内容可能含私有仓库地址）。
func writeKiriConfigMap(path string, raw map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(raw, ``, `  `)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf(`创建 Kiri 配置目录失败: %w`, err)
	}
	if old, rerr := os.ReadFile(path); rerr == nil { // #nosec G304 -- path 由 KiriConfigPath 固定生成
		if berr := os.WriteFile(path+kiriConfigBackupSuffix, old, 0600); berr != nil { // #nosec G703 -- 同目录固定后缀备份，路径不可由请求注入
			return fmt.Errorf(`备份 Kiri 配置失败: %w`, berr)
		}
	}
	tmp := path + `.gopanel.tmp`
	if err = os.WriteFile(tmp, append(data, '\n'), 0600); err != nil { // #nosec G703 -- 同目录临时文件，随后原子重命名
		return fmt.Errorf(`写入 Kiri 配置失败: %w`, err)
	}
	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`替换 Kiri 配置失败: %w`, err)
	}
	return nil
}

// kiriStringList 解析 JSON 字符串数组，解析失败按空列表处理（不阻塞其它字段）。
func kiriStringList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return []string{}
	}
	return list
}

// mustKiriRaw 序列化列表；列表已经校验过，失败只可能是内部编码错误。
func mustKiriRaw(list []string) json.RawMessage {
	data, err := json.Marshal(list)
	if err != nil {
		return json.RawMessage(`[]`)
	}
	return data
}

// validateKiriList 去空白、去重并校验条目：接受 URL、host:port 或私有网段。
func validateKiriList(items []string, max int, label string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, raw := range items {
		item := strings.TrimSpace(raw)
		if strings.Compare(item, ``) == 0 {
			continue
		}
		if len(item) > 300 || strings.ContainsAny(item, " \t\r\n") {
			return nil, fmt.Errorf(`%s 条目不合法: %s`, label, item)
		}
		if err := validateKiriEntry(item); err != nil {
			return nil, fmt.Errorf(`%s 条目不合法: %w`, label, err)
		}
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
		if len(out) > max {
			return nil, fmt.Errorf(`%s 最多 %d 条`, label, max)
		}
	}
	return out, nil
}

// validateKiriEntry 拒绝凭据，并只放行 http(s) URL、host[:port] 或 CIDR 网段。
func validateKiriEntry(item string) error {
	if _, _, err := net.ParseCIDR(item); err == nil {
		return nil
	}
	host := item
	if strings.Contains(item, `://`) {
		parsed, err := url.Parse(item)
		if err != nil || parsed.User != nil || (!strings.EqualFold(parsed.Scheme, `http`) && !strings.EqualFold(parsed.Scheme, `https`)) {
			return fmt.Errorf(`不接受凭据或非法协议: %s`, item)
		}
		host = parsed.Host
	}
	if strings.Compare(host, ``) == 0 {
		return fmt.Errorf(`地址为空: %s`, item)
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return nil
	}
	if net.ParseIP(host) != nil || strings.Contains(host, `.`) {
		return nil
	}
	return fmt.Errorf(`需为主机名、host:port 或网段: %s`, item)
}
