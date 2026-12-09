// daemon_config_validate.go daemon.json 写入前的字段校验。
//
// 从 daemon_config.go 拆出（单文件 ≤ 300 行门禁）：读写是「搬字段」，
// 校验是「判断这个值会不会把 Docker 写死」——两件事的判断依据完全不同，
// 混在一起改一处总要看另一处。
//
// 这里的每个校验都对应一类真实故障：
//   - fixed-cidr-v6 / default-address-pool / bip 写错 → dockerd 起不来；
//   - storage-driver 写了后端文件系统不支持的驱动 → dockerd 起不来；
//   - ulimit 写了 `nofile=1.5` 这种 → dockerd 起不来。
//
// 共同点是：它们**不该**留到重启之后才告诉用户 —— 因此这里是**拦截**而非
// 提示：校验不过就不落盘、返回 400，而不是写进去再给一句警告。
package container

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// ulimitValuePattern ulimit 取值：数字或 `soft/hard`（两段都是数字）
var ulimitValuePattern = regexp.MustCompile(`^\d+(/\d+)?$`)

// validateDaemonInput 写入 daemon.json 前的整体校验。
//
// 逐项返回**第一条**拦截原因：一次只让用户改一件事，比堆一屏错误更好改。
// 校验通过时顺便把镜像加速原地归一化（去尾斜杠 + 去重），让落盘值即比对口径。
func validateDaemonInput(in *DaemonConfig) error {
	// 镜像加速先归一化（去尾斜杠 + 去重）再校验：落盘值即比对口径
	mirrors, err := validateRegistryMirrors(in.RegistryMirrors)
	if err != nil {
		return err
	}
	in.RegistryMirrors = mirrors
	// 每个校验的内部错误都带业务错误码（CONFLICT / INVALID），handler 按码回 400
	// 并给出可执行提示，而不是把校验消息当成「服务内部错误」抛 500。
	if err := validateIPv6Combination(in); err != nil {
		return err
	}
	if err := validateFixedCIDRv6(in); err != nil {
		return err
	}
	if err := validateAddressPool(in); err != nil {
		return err
	}
	if err := validateStorageDriver(in.StorageDriver); err != nil {
		return err
	}
	if err := validateConcurrentDownloads(in.MaxConcurrentDownloads); err != nil {
		return err
	}
	return validateULimits(in.DefaultULimits)
}

// conflictError 互斥配置项的错误（如地址池与 bip 同时配置）—— 带专属错误码。
func conflictError(format string, args ...any) error {
	return berrors.New(berrors.CodeDockerDaemonConfigConflict, fmt.Sprintf(format, args...))
}

// invalidError 配置值不合法（格式 / 枚举 / 范围）—— 带专属错误码。
func invalidError(format string, args ...any) error {
	return berrors.New(berrors.CodeDockerDaemonConfigInvalid, fmt.Sprintf(format, args...))
}

// validateIPv6Combination 校验 IPv6 相关字段之间的**组合**是否会让 dockerd 拒绝启动。
//
// 单看每个字段都合法，组合起来却能直接把 Docker 写死 —— 这两条规则出自 dockerd
// 自身的启动检查，不是我们的偏好：
//
//   - `ip6tables: true` 而未开 `experimental`：
//     dockerd 报 "ip6tables rules are only available if experimental features are enabled"；
//   - `ipv6: true` 而未配 `fixed-cidr-v6`：
//     dockerd 报 "IPv6 is enabled for the default bridge, but no subnet is configured"。
//
// 两条错误都发生在**守护进程启动阶段**，一旦写进 daemon.json，重启得到的不是
// 「配置没生效」而是「Docker 起不来、全机容器停摆」。因此拦在写盘之前，
// 把报错留在面板里，别拿整机容器去试。
//
// 只在 `ipv6` 打开时才校验地址池那条：`ipv6` 关着时 Docker 根本不看这个字段
// （写残留地址池不会拦启动），此时报错属于误伤。
func validateIPv6Combination(in *DaemonConfig) error {
	if !in.IPv6 {
		return nil
	}
	if in.IP6Tables && !in.Experimental {
		return invalidError(`ip6tables 需要同时开启「试验特性」才能使用（dockerd 会拒绝启动），` +
			`请一并勾选 experimental，或关闭 ip6tables`)
	}
	if strings.Compare(in.FixedCIDRv6, ``) == 0 {
		return invalidError(`开启 IPv6 时必须填写 IPv6 地址池（fixed-cidr-v6，如 fd00:abcd::/64），` +
			`否则 dockerd 会拒绝启动`)
	}
	return nil
}

// validateFixedCIDRv6 校验 IPv6 地址池：必须是合法 IPv6 CIDR。
//
// daemon.json 里写错这个字段不是「配置不生效」而是「Docker 起不来」——
// 值得在写盘前拦一道，把报错留在面板里而不是重启之后。
func validateFixedCIDRv6(in *DaemonConfig) error {
	if !in.IPv6 || strings.Compare(in.FixedCIDRv6, ``) == 0 {
		return nil
	}
	prefix, err := netip.ParsePrefix(in.FixedCIDRv6)
	if err != nil || !prefix.Addr().Is6() {
		return invalidError(`IPv6 地址池不合法（需如 fd00:abcd::/64）: %s`, in.FixedCIDRv6)
	}
	return nil
}

// validateAddressPool 校验默认地址池与 bip。
//
// default-address-pool 与 bip 都在配「容器网络从哪段地址拿 IP」：两者同时
// 出现时行为随版本而异（有的版本 bip 压过地址池，有的直接报冲突），
// 与其让用户对着「配置了却不生效」猜，不如在写盘时就说清楚只能选一边。
// 另外地址池的 size 必须大于 base 的前缀长度，否则切不出子网。
func validateAddressPool(in *DaemonConfig) error {
	if strings.Compare(in.DefaultAddressPool, ``) != 0 {
		prefix, err := netip.ParsePrefix(in.DefaultAddressPool)
		if err != nil || !prefix.Addr().Is4() {
			return invalidError(`默认地址池不合法（需如 10.20.0.0/16）: %s`, in.DefaultAddressPool)
		}
		if strings.Compare(in.BIP, ``) != 0 {
			return conflictError(`默认地址池（%s）与 bip（%s）互斥：两者都在配容器网络从哪段地址取 IP，只能保留一项`,
				in.DefaultAddressPool, in.BIP)
		}
		size, sizeErr := poolSizeValue(in.DefaultAddressPoolSize)
		if sizeErr != nil {
			return sizeErr
		}
		if size > 0 && size <= prefix.Bits() {
			return invalidError(`地址池前缀长度 %d 必须大于地址池本身的 %d，否则切不出子网`,
				size, prefix.Bits())
		}
	}
	if strings.Compare(in.BIP, ``) != 0 {
		prefix, err := netip.ParsePrefix(in.BIP)
		if err != nil || !prefix.Addr().Is4() {
			return invalidError(`bip 不合法（需如 172.17.0.1/16）: %s`, in.BIP)
		}
	}
	if in.DefaultAddressPoolSize < 0 || in.DefaultAddressPoolSize > 32 {
		return invalidError(`地址池前缀长度需在 0-32 之间: %d`, in.DefaultAddressPoolSize)
	}
	return nil
}

// poolSizeValue 地址池前缀长度的合法取值（0 表示未填写）
func poolSizeValue(size int) (int, error) {
	if size < 0 || size > 32 {
		return 0, invalidError(`地址池前缀长度需在 0-32 之间: %d`, size)
	}
	return size, nil
}

// validateStorageDriver 校验存储驱动取值。
//
// 三层，全部在写盘之前：拼写（枚举内）→ 数据目录所在文件系统是否支持。
// 后一层是这个字段真正的门槛 —— ext4 上写 btrfs 与写一个不存在的驱动没有
// 区别，dockerd 都会拒绝启动。文件系统探测不到时只做拼写校验：没有依据就
// 不下支持与否的结论，此时拦下会误伤能用的配置。
func validateStorageDriver(driver string) error {
	return validateStorageDriverOn(driver, daemonDataRoot())
}

// validateStorageDriverOn 指定数据目录下的驱动校验（路径注入便于单测）。
func validateStorageDriverOn(driver, dataRoot string) error {
	if strings.Compare(driver, ``) == 0 {
		return nil
	}
	if _, ok := storageDrivers[driver]; !ok {
		return invalidError(`存储驱动不在 Docker 支持的范围内: %s`, driver)
	}
	fsType, mountPoint := dataRootFilesystem(dataRoot)
	if strings.Compare(fsType, fsUnknown) == 0 || driverSupportedOn(driver, fsType) {
		return nil
	}
	return invalidError(`存储驱动 %s 不被数据目录所在文件系统支持：%s 位于 %s（%s），`+
		`该文件系统下可用的是 %s`,
		driver, dataRoot, mountPoint, fsType, strings.Join(sortedDriverNames(supportedDriversOn(fsType)), ` / `))
}

// daemonDataRoot 宿主机的 Docker 数据目录（探测文件系统用）。
//
// 读一次 daemon.json 的 data-root 而不是用全局变量：用户改完 data-root 但
// 还没重启时，校验要跟着**新目录**所在的文件系统走。
func daemonDataRoot() string {
	cfg, err := (&Service{}).GetDaemonConfig()
	if err != nil || cfg == nil {
		return defaultDataRoot
	}
	return dataRootForProbe(cfg, ``)
}

// validateULimits 校验 default-ulimits 取值（数字或 soft/hard）
func validateULimits(limits map[string]string) error {
	for key, val := range limits {
		text := strings.TrimSpace(val)
		if strings.Compare(text, ``) == 0 {
			continue
		}
		if !ulimitValuePattern.MatchString(text) {
			return invalidError(`ulimit %s 取值不合法（需如 65535 或 1024/65535）: %s`, key, text)
		}
		for _, part := range strings.Split(text, `/`) {
			if n, err := strconv.Atoi(part); err != nil || n < 0 {
				return invalidError(`ulimit %s 取值不合法（需如 65535 或 1024/65535）: %s`, key, text)
			}
		}
	}
	return nil
}

// storageDrivers Docker 支持的存储驱动枚举（写法与 daemon.json 一致）。
//
// 值语义见 docker 官方文档 storage-driver 一节；这里只做拼写与范围拦截。
// 枚举保留 devicemapper / aufs / overlay 这几个**已被弃用**的名字，是为了让
// 「历史配置里写着它们」的机器能明确收到一句可读的错误，而不是被当成拼写错误。
var storageDrivers = map[string]struct{}{
	`overlay2`:       {},
	`fuse-overlayfs`: {},
	`btrfs`:          {},
	`zfs`:            {},
	`vfs`:            {},
	`devicemapper`:   {},
	`overlay`:        {},
	`aufs`:           {},
}
