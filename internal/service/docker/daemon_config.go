// daemon_config.go Docker 守护进程配置（daemon.json）读写。
//
// 二进制宿主机安装：直接读写本机 /etc/docker/daemon.json。
package docker

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// DaemonConfig Docker 守护进程配置（对应 /etc/docker/daemon.json）。
//
// 只暴露面板常用字段；未列出的字段在更新时保留原值（合并写入）。
type DaemonConfig struct {
	// RegistryMirrors 镜像加速 URL 列表
	RegistryMirrors []string `json:"registry-mirrors"`
	// CgroupDriver cgroupfs / systemd
	CgroupDriver string `json:"cgroup-driver"`
	// Iptables 是否启用 iptables 规则自动配置
	Iptables bool `json:"iptables"`
	// LiveRestore 守护进程崩溃时保留运行容器
	LiveRestore bool `json:"live-restore"`
	// IPv6 是否在 daemon 层启用 IPv6（对应 daemon.json 的 ipv6，默认关闭）
	IPv6 bool `json:"ipv6"`
	// EnableIPv6 是否给新建网络默认启用 IPv6（对应 enable-ipv6，缺省跟随 IPv6）
	EnableIPv6 bool `json:"enable-ipv6"`
	// IP6Tables 是否用 ip6tables 下发 IPv6 的 NAT / 隔离规则
	IP6Tables bool `json:"ip6tables"`
	// FixedCIDRv6 显式指定的 IPv6 地址池（对应 fixed-cidr-v6，可空）
	FixedCIDRv6 string `json:"fixed-cidr-v6,omitempty"`
	// Experimental 是否开启试验特性（IPv6 地址池等需要它）
	Experimental bool `json:"experimental"`
	// LogMaxSize 日志单文件大小（如 "10m"）
	LogMaxSize string `json:"log-max-size,omitempty"`
	// LogMaxFile 日志保留份数
	LogMaxFile int `json:"log-max-file,omitempty"`
	// DataRoot Docker 数据根目录
	DataRoot string `json:"data-root,omitempty"`
}

// daemonJSONPath 解析 daemon.json 在当前环境下的路径（本机 /etc/docker/daemon.json）。
func daemonJSONPath() string {
	return `/etc/docker/daemon.json`
}

// GetDaemonConfig 读取宿主机 Docker 守护进程配置。
func (s *Service) GetDaemonConfig() (*DaemonConfig, error) {
	path := daemonJSONPath()
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// 配置文件不存在返回空配置
			return &DaemonConfig{Iptables: true}, nil
		}
		logger.Error(`读取 daemon.json 失败`, zap.String(`path`, path), zap.Error(err))
		return nil, fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, fmt.Errorf(`解析 daemon.json 失败: %w`, err)
	}
	cfg := &DaemonConfig{Iptables: true}
	if v, ok := rawMap[`registry-mirrors`].([]any); ok {
		for _, item := range v {
			if s, ok := item.(string); ok {
				cfg.RegistryMirrors = append(cfg.RegistryMirrors, s)
			}
		}
	}
	if v, ok := rawMap[`cgroup-driver`].(string); ok {
		cfg.CgroupDriver = v
	}
	if v, ok := rawMap[`iptables`].(bool); ok {
		cfg.Iptables = v
	}
	if v, ok := rawMap[`live-restore`].(bool); ok {
		cfg.LiveRestore = v
	}
	if v, ok := rawMap[`log-opts`].(map[string]any); ok {
		if size, ok := v[`max-size`].(string); ok {
			cfg.LogMaxSize = size
		}
		if file, ok := v[`max-file`].(string); ok {
			var n int
			if _, err := fmt.Sscanf(file, `%d`, &n); err == nil {
				cfg.LogMaxFile = n
			}
		}
	}
	if v, ok := rawMap[`data-root`].(string); ok {
		cfg.DataRoot = v
	}
	readDockerIPv6(rawMap, cfg)
	return cfg, nil
}

// readDockerIPv6 读 daemon.json 里的 IPv6 相关字段。
//
// `enable-ipv6` 缺省时跟随 `ipv6`：Docker 自身的默认行为就是这样，面板不对
// 「文件里没写」这件事擅自解释成「关闭」。
func readDockerIPv6(rawMap map[string]any, cfg *DaemonConfig) {
	if v, ok := rawMap[`ipv6`].(bool); ok {
		cfg.IPv6 = v
	}
	cfg.EnableIPv6 = cfg.IPv6
	if v, ok := rawMap[`enable-ipv6`].(bool); ok {
		cfg.EnableIPv6 = v
	}
	if v, ok := rawMap[`ip6tables`].(bool); ok {
		cfg.IP6Tables = v
	}
	if v, ok := rawMap[`fixed-cidr-v6`].(string); ok {
		cfg.FixedCIDRv6 = v
	}
	if v, ok := rawMap[`experimental`].(bool); ok {
		cfg.Experimental = v
	}
}

// UpdateDaemonConfig 合并更新 daemon.json（保留未提及字段）。
func (s *Service) UpdateDaemonConfig(in *DaemonConfig) error {
	in.FixedCIDRv6 = strings.TrimSpace(in.FixedCIDRv6)
	if err := validateFixedCIDRv6(in); err != nil {
		return err
	}
	path := daemonJSONPath()
	// 读现有配置
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	merged := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &merged)
	}
	// 写入面板管理的字段
	if len(in.RegistryMirrors) > 0 {
		merged[`registry-mirrors`] = in.RegistryMirrors
	} else {
		delete(merged, `registry-mirrors`)
	}
	if in.CgroupDriver != `` {
		merged[`cgroup-driver`] = in.CgroupDriver
	}
	merged[`iptables`] = in.Iptables
	merged[`live-restore`] = in.LiveRestore
	if in.LogMaxSize != `` || in.LogMaxFile > 0 {
		logOpts, _ := merged[`log-opts`].(map[string]any)
		if logOpts == nil {
			logOpts = map[string]any{}
		}
		if in.LogMaxSize != `` {
			logOpts[`max-size`] = in.LogMaxSize
		}
		if in.LogMaxFile > 0 {
			logOpts[`max-file`] = fmt.Sprintf(`%d`, in.LogMaxFile)
		}
		merged[`log-opts`] = logOpts
	}
	if in.DataRoot != `` {
		merged[`data-root`] = in.DataRoot
	}
	writeDockerIPv6(merged, in)
	out, err := json.MarshalIndent(merged, ``, `  `)
	if err != nil {
		return fmt.Errorf(`序列化 daemon.json 失败: %w`, err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		logger.Error(`写入 daemon.json 失败`, zap.String(`path`, path), zap.Error(err))
		return fmt.Errorf(`写入 daemon.json 失败: %w`, err)
	}
	logger.Info(`daemon.json 已更新，需重启 Docker 生效`, zap.String(`path`, path))
	return nil
}

// validateDaemonJSONContent 校验 daemon.json 文本是否为合法 JSON 对象。
//
// 重启前预检与写入前校验共用同一口径：Docker 读不懂的配置，不该被送进
// systemctl restart 里试错。
func validateDaemonJSONContent(raw []byte) error {
	var obj map[string]any
	return json.Unmarshal(raw, &obj)
}

// validateFixedCIDRv6 校验 IPv6 地址池：必须是合法 IPv6 CIDR。
//
// daemon.json 里写错这个字段不是「配置不生效」而是「Docker 起不来」——
// 值得在写盘前拦一道，把报错留在面板里而不是重启之后。
func validateFixedCIDRv6(in *DaemonConfig) error {
	if !in.IPv6 || in.FixedCIDRv6 == `` {
		return nil
	}
	prefix, err := netip.ParsePrefix(in.FixedCIDRv6)
	if err != nil || !prefix.Addr().Is6() {
		return fmt.Errorf(`IPv6 地址池不合法（需如 fd00:abcd::/64）: %s`, in.FixedCIDRv6)
	}
	return nil
}

// writeDockerIPv6 把 IPv6 相关字段合并进 daemon.json。
//
// 三处取舍：
//   - `enable-ipv6` 是选项、也是「没说就跟随 ipv6」的字段：值不同的才写，
//     相同就删掉，免得多出一行与 ipv6 重复且可能被改歪的配置；
//   - 关闭 IPv6 时把 `fixed-cidr-v6` / `ip6tables` 一并清掉（留着等于残留一条
//     指向已关闭能力的地址池，重启时 Docker 是否报错要看版本）；
//   - `fixed-cidr-v6` 必须是 IPv6 CIDR。写错会让 Docker 直接起不来，
//     这是 daemon.json 里少数「写错就整机容器全停」的字段，值得在这里拦一道。
func writeDockerIPv6(merged map[string]any, in *DaemonConfig) {
	merged[`ipv6`] = in.IPv6
	if in.EnableIPv6 == in.IPv6 {
		delete(merged, `enable-ipv6`)
	} else {
		merged[`enable-ipv6`] = in.EnableIPv6
	}
	if !in.IPv6 {
		delete(merged, `fixed-cidr-v6`)
		delete(merged, `ip6tables`)
	} else {
		if in.FixedCIDRv6 != `` {
			merged[`fixed-cidr-v6`] = in.FixedCIDRv6
		} else {
			delete(merged, `fixed-cidr-v6`)
		}
		if in.IP6Tables {
			merged[`ip6tables`] = true
		} else {
			delete(merged, `ip6tables`)
		}
	}
	if in.Experimental {
		merged[`experimental`] = true
	} else {
		delete(merged, `experimental`)
	}
}
