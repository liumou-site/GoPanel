// daemon_config.go Docker 守护进程配置（daemon.json）读写。
//
// 二进制宿主机安装：直接读写本机 /etc/docker/daemon.json。
package docker

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// mirrorDefault 镜像加速的「缺省值」：daemon.json 没写 registry-mirrors 时
// Docker 走 Docker Hub 官方地址。配置页要显示实际生效值，就得把这种
// 「没写」翻译成它真正的含义，而不是留一片空白。
const (
	mirrorDefault      = `https://registry-1.docker.io`
	mirrorDefaultShort = `Docker Hub（未配置镜像加速）`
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
	// StorageDriver 存储驱动（overlay2 / devicemapper / btrfs / zfs / vfs，可空）
	StorageDriver string `json:"storage-driver,omitempty"`
	// DefaultAddressPool 默认 bridge 网络的 IPv4 地址池（如 10.20.0.0/16）
	DefaultAddressPool string `json:"default-address-pool,omitempty"`
	// DefaultAddressPoolSize 从地址池切分的子网前缀长度（如 24）
	DefaultAddressPoolSize int `json:"default-address-pool-size,omitempty"`
	// BIP 默认 bridge 网络地址（如 172.17.0.1/16），与地址池二选一
	BIP string `json:"bip,omitempty"`
	// MaxConcurrentDownloads 最大并行下载数
	MaxConcurrentDownloads int `json:"max-concurrent-downloads,omitempty"`
	// MaxConcurrentUploads 最大并行上传数
	MaxConcurrentUploads int `json:"max-concurrent-uploads,omitempty"`
	// DefaultULimits 容器默认 ulimit（键为 nofile / nproc 等）
	DefaultULimits map[string]string `json:"default-ulimits,omitempty"`
}

// daemonJSONPath 解析 daemon.json 在当前环境下的路径（本机 /etc/docker/daemon.json）。
func daemonJSONPath() string {
	return `/etc/docker/daemon.json`
}

// UpdateDaemonConfig 合并更新 daemon.json（保留未提及字段）。
//
// 三道校验都发生在**写盘之前**，顺序即严重度：值本身合法 → 字段在当前引擎
// 版本存在 → 版本整体达标。写盘之后再发现问题的代价是「重启后 Docker 起不来」，
// 而这个代价由用户的全机容器承担，不该省这一步。
func (s *Service) UpdateDaemonConfig(in *DaemonConfig) error {
	in.FixedCIDRv6 = strings.TrimSpace(in.FixedCIDRv6)
	if err := validateDaemonInput(in); err != nil {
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
	writeDockerBase(merged, in)
	writeDockerRuntime(merged, in)
	writeDockerIPv6(merged, in)

	// 版本边界校验：拿引擎真实版本比对每个会被写入的字段。
	// 版本读不到时不拦（配置页在引擎未就绪时仍要能编辑），由界面提示「版本未知」。
	if err := s.validateVersionCompatibility(merged); err != nil {
		return err
	}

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

// validateVersionCompatibility 用当前引擎版本校验待写入的字段是否相容。
//
// 引擎版本读不到（未安装 / 未运行 / 解析失败）视为「未知」并放行：没有版本
// 就没有判断依据，此时报版本错误属于臆断。真正的最后一道闸是重启前的预检，
// 那时引擎状态已知，见 daemon_precheck.go 的 verifyDaemonRestart。
func (s *Service) validateVersionCompatibility(merged map[string]any) error {
	v, err := s.EngineVersion()
	if err != nil {
		logger.Info(`无法获取 Docker 版本，跳过配置项版本校验`, zap.Error(err))
		return nil
	}
	return validateOptionVersions(merged, v, v.Known())
}

// writeDockerBase 写入面板的基础字段：镜像加速 / cgroup / iptables / live-restore / 日志 / 数据目录。
//
// 空值一律「删键」而不是写空串：daemon.json 里留一个空字段，Docker 可能
// 拒绝启动或悄悄回退默认值，面板没配的东西不该在文件里留下痕迹。
func writeDockerBase(merged map[string]any, in *DaemonConfig) {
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
	} else {
		delete(merged, `data-root`)
	}
}

// writeDockerRuntime 写入存储 / 网络 / 并发 / ulimit 字段。
//
// 两块会在**重启时决定 Docker 能不能起来**的配置，写盘前先由
// validateDaemonInput 拦一道：存储驱动写错（如 ext4 上写 btrfs）会让
// dockerd 直接拒绝启动，而校验只能在写盘前做 —— 写完再拦，
// 上一次重启的现场已经被覆盖了。
func writeDockerRuntime(merged map[string]any, in *DaemonConfig) {
	setOrDeleteString(merged, `storage-driver`, in.StorageDriver)
	if in.DefaultAddressPool != `` {
		pool := map[string]any{`base`: in.DefaultAddressPool}
		if in.DefaultAddressPoolSize > 0 {
			pool[`size`] = in.DefaultAddressPoolSize
		}
		merged[`default-address-pool`] = pool
	} else {
		delete(merged, `default-address-pool`)
	}
	setOrDeleteString(merged, `bip`, in.BIP)
	setOrDeleteNumber(merged, `max-concurrent-downloads`, in.MaxConcurrentDownloads)
	setOrDeleteNumber(merged, `max-concurrent-uploads`, in.MaxConcurrentUploads)
	if len(in.DefaultULimits) > 0 {
		limits := map[string]any{}
		for key, val := range in.DefaultULimits {
			if strings.TrimSpace(val) == `` {
				continue
			}
			limits[key] = val
		}
		merged[`default-ulimits`] = limits
	} else {
		delete(merged, `default-ulimits`)
	}
}

// setOrDeleteString 非空则写、空则删（避免在 daemon.json 里留下空字段）
func setOrDeleteString(merged map[string]any, key, value string) {
	if value != `` {
		merged[key] = value
		return
	}
	delete(merged, key)
}

// setOrDeleteNumber 大于 0 则写、否则删
func setOrDeleteNumber(merged map[string]any, key string, value int) {
	if value > 0 {
		merged[key] = value
		return
	}
	delete(merged, key)
}

// validateDaemonJSONContent 校验 daemon.json 文本是否为合法 JSON 对象。
//
// 重启前预检与写入前校验共用同一口径：Docker 读不懂的配置，不该被送进
// systemctl restart 里试错。
func validateDaemonJSONContent(raw []byte) error {
	var obj map[string]any
	return json.Unmarshal(raw, &obj)
}
