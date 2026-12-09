// daemon_config_runtime_test.go 新增配置项（存储 / 网络 / 并发 / ulimit）的读写与校验单测。
//
// 这些字段的特点是「写错就起不来」：存储驱动不匹配文件系统、地址池切不出子网、
// ulimit 写成小数 —— 全都得在写盘前拦住，而不是等重启失败再回滚。因此
// 校验函数是本文件的重点。
package container

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestParseDaemonConfigRuntime 校验存储 / 网络 / 并发 / ulimit 的读取口径。
func TestParseDaemonConfigRuntime(t *testing.T) {
	raw := `{
      "storage-driver": "overlay2",
      "default-address-pool": {"base": "10.20.0.0/16", "size": 24},
      "max-concurrent-downloads": 5,
      "max-concurrent-uploads": 3,
      "default-ulimits": {"nofile": "1024/65535", "nproc": 4096}
    }`
	cfg := parseForTest(t, raw)
	if strings.Compare(cfg.StorageDriver, `overlay2`) != 0 {
		t.Fatalf("存储驱动读取错误: %+v", cfg)
	}
	if strings.Compare(cfg.DefaultAddressPool, `10.20.0.0/16`) != 0 || cfg.DefaultAddressPoolSize != 24 {
		t.Fatalf("地址池读取错误: %+v", cfg)
	}
	if cfg.MaxConcurrentDownloads != 5 || cfg.MaxConcurrentUploads != 3 {
		t.Fatalf("并发数读取错误: %+v", cfg)
	}
	if strings.Compare(cfg.DefaultULimits[`nofile`], `1024/65535`) != 0 || strings.Compare(cfg.DefaultULimits[`nproc`], `4096`) != 0 {
		t.Fatalf("ulimit 读取错误: %+v", cfg.DefaultULimits)
	}
}

// TestParseDaemonConfigEmptyDefaults iptables 缺省为开，其余布尔项缺省为关。
func TestParseDaemonConfigEmptyDefaults(t *testing.T) {
	cfg := parseForTest(t, `{}`)
	if !cfg.Iptables {
		t.Fatalf("iptables 未写时应为默认开: %+v", cfg)
	}
	if cfg.LiveRestore || cfg.IPv6 || cfg.Experimental {
		t.Fatalf("其余布尔项未写时应为关: %+v", cfg)
	}
}

// TestWriteDockerRuntime 校验写入：空值删键，非空值落盘，地址池与 bip 一起写。
func TestWriteDockerRuntime(t *testing.T) {
	t.Run(`空值删键`, func(t *testing.T) {
		merged := map[string]any{`storage-driver`: `overlay2`, `bip`: `172.17.0.1/16`}
		writeDockerRuntime(merged, &DaemonConfig{})
		for _, key := range []string{`storage-driver`, `bip`, `default-address-pool`, `default-ulimits`} {
			if _, ok := merged[key]; ok {
				t.Fatalf("空配置不应在 daemon.json 留下 %q: %v", key, merged)
			}
		}
	})
	t.Run(`非空值写入`, func(t *testing.T) {
		merged := map[string]any{}
		writeDockerRuntime(merged, &DaemonConfig{
			StorageDriver:          `overlay2`,
			BIP:                    `172.17.0.1/16`,
			MaxConcurrentDownloads: 5,
			DefaultULimits:         map[string]string{`nofile`: `65535`, `empty`: `  `},
		})
		if merged[`storage-driver`] != `overlay2` || merged[`bip`] != `172.17.0.1/16` {
			t.Fatalf("字段未写入: %v", merged)
		}
		if merged[`max-concurrent-downloads`] != 5 {
			t.Fatalf("并发数未写入: %v", merged)
		}
		limits, ok := merged[`default-ulimits`].(map[string]any)
		if !ok || len(limits) != 1 {
			t.Fatalf("空白 ulimit 应被丢弃: %v", merged[`default-ulimits`])
		}
	})
}

// TestValidateAddressPool 地址池校验：格式、size 关系、与 bip 互斥。
func TestValidateAddressPool(t *testing.T) {
	cases := []struct {
		name    string
		pool    string
		size    int
		bip     string
		wantErr bool
	}{
		{name: `合法`, pool: `10.20.0.0/16`, size: 24},
		{name: `合法无 size`, pool: `10.20.0.0/16`},
		{name: `格式错误`, pool: `10.20.0.0`, wantErr: true},
		{name: `写成 IPv6`, pool: `fd00::/64`, wantErr: true},
		{name: `size 不大于池`, pool: `10.20.0.0/16`, size: 16, wantErr: true},
		{name: `size 越界`, pool: `10.20.0.0/16`, size: 33, wantErr: true},
		{name: `与 bip 同时配置`, pool: `10.20.0.0/16`, bip: `172.17.0.1/16`, wantErr: true},
		{name: `bip 合法`, bip: `172.17.0.1/16`},
		{name: `bip 格式错误`, bip: `172.17.0.1`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAddressPool(&DaemonConfig{
				DefaultAddressPool:     tc.pool,
				DefaultAddressPoolSize: tc.size,
				BIP:                    tc.bip,
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v，期望出错=%v", err, tc.wantErr)
			}
		})
	}
}

// TestValidateStorageDriver 存储驱动只接受枚举内的取值（拼写层）。
//
// 枚举内还要过「文件系统支持」那一关，后者取决于宿主机挂载情况，
// 因此这里注入一个空挂载表，单独验证拼写判断；组合判断见
// daemon_storage_capability_test.go。
func TestValidateStorageDriver(t *testing.T) {
	withEmptyMounts(t, func() {
		for _, ok := range []string{``, `overlay2`, `vfs`, `btrfs`} {
			if err := validateStorageDriverOn(ok, `/var/lib/docker`); err != nil {
				t.Fatalf("%q 在探测不到文件系统时应被接受: %v", ok, err)
			}
		}
		for _, bad := range []string{`ext4`, `overlay3`, `fuse-overlayfs `} {
			if err := validateStorageDriverOn(bad, `/var/lib/docker`); err == nil {
				t.Fatalf("%q 应被拒绝", bad)
			}
		}
	})
}

// TestValidateULimits ulimit 取值必须是数字或 soft/hard。
func TestValidateULimits(t *testing.T) {
	cases := []struct {
		value   string
		wantErr bool
	}{
		{value: `65535`},
		{value: `1024/65535`},
		{value: ``},
		{value: `1.5`, wantErr: true},
		{value: `1024/`, wantErr: true},
		{value: `-1`, wantErr: true},
		{value: `unlimited`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			err := validateULimits(map[string]string{`nofile`: tc.value})
			if (err != nil) != tc.wantErr {
				t.Fatalf("value=%q err=%v，期望出错=%v", tc.value, err, tc.wantErr)
			}
		})
	}
}

// TestValidateConcurrentDownloads 并行下载数区间：0=未配置放行，1~32 合法，越界拦截。
func TestValidateConcurrentDownloads(t *testing.T) {
	cases := []struct {
		n  int
		ok bool
	}{
		{0, true}, {1, true}, {8, true}, {32, true},
		{-1, false}, {33, false}, {100, false},
	}
	for _, tc := range cases {
		err := validateConcurrentDownloads(tc.n)
		if (err == nil) != tc.ok {
			t.Fatalf("validateConcurrentDownloads(%d) err=%v，期望合法=%v", tc.n, err, tc.ok)
		}
	}
}

// parseForTest 把 daemon.json 文本解析成面板结构体。
func parseForTest(t *testing.T, raw string) *DaemonConfig {
	t.Helper()
	var rawMap map[string]any
	if err := json.Unmarshal([]byte(raw), &rawMap); err != nil {
		t.Fatalf("解析测试数据失败: %v", err)
	}
	cfg := parseDaemonConfig(rawMap)
	readDockerIPv6(rawMap, cfg)
	return cfg
}
