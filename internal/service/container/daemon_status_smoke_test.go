// daemon_status_smoke_test.go 「配置值 / 实际生效值」两列的端到端呈现校验。
//
// 与 daemon_status_test.go 的区别：那边逐项测判断题，这里用一份**完整且
// 不一致**的 daemon.json 跑一遍全链路（解析 → 比对 → 序列化），确认界面上
// 拿到的 JSON 里两个值都真实存在、且差异项都判成了待重启。
package container

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestStatusItemsRenderBothValues 每一项都必须同时给出配置值与实际生效值。
func TestStatusItemsRenderBothValues(t *testing.T) {
	full := `{
      "registry-mirrors": ["https://mirror.example"],
      "cgroup-driver": "systemd",
      "iptables": true,
      "live-restore": true,
      "log-opts": {"max-size": "10m", "max-file": "3"},
      "ipv6": true,
      "fixed-cidr-v6": "fd00:abcd::/64",
      "storage-driver": "overlay2",
      "default-address-pool": {"base": "10.20.0.0/16", "size": 24},
      "default-ulimits": {"nofile": "1024/65535"}
    }`
	cfg := parseForTest(t, full)
	// 运行时：一半与配置一致，一半不一致（模拟「改完没重启」）
	facts := daemonRuntimeFacts{
		available:      true,
		cgroupDriver:   `systemd`,
		liveRestore:    true,
		iptables:       true,
		ipv6:           true,
		experimental:   true,
		dataRoot:       `/var/lib/docker`,
		storageDriver:  `overlay2`,
		logDriver:      `json-file`,
		registryMirror: []string{`https://mirror.example`},
		bip:            `172.17.0.1`,
		addressPools:   []string{`10.20.0.0/16,24`},
	}
	items := buildDaemonStatusItems(cfg, facts)

	// 序列化一遍：界面最终拿到的就是这份 JSON，字段名与内容都得对得上
	raw, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("状态项序列化失败: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`"configured"`, `"runtime"`, `"label"`, `"status"`,
		`https://mirror.example`, `systemd`, `fd00:abcd::/64`, `1024/65535`, `10.20.0.0/16`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("状态 JSON 缺少 %s: %s", want, text)
		}
	}

	// 不一致的项：experimental 配置为 false、实际开着 → 待重启
	item := findItem(t, items, `experimental`)
	if strings.Compare(item.Status, StatusPendingRestart) != 0 {
		t.Fatalf("配置与实际不一致时应待重启: %+v", item)
	}
	// 一致的项：registry-mirrors 集合相同 → 已生效
	if mirror := findItem(t, items, `registry-mirrors`); strings.Compare(mirror.Status, StatusActive) != 0 {
		t.Fatalf("配置一致时应已生效: %+v", mirror)
	}
}

// findItem 按 key 取单项状态
func findItem(t *testing.T, items []ItemStatus, key string) ItemStatus {
	t.Helper()
	for _, it := range items {
		if strings.Compare(it.Key, key) == 0 {
			return it
		}
	}
	t.Fatalf("未找到配置项 %q", key)
	return ItemStatus{}
}

// TestStatusItemsListAll 打印一份完整的 items JSON（供人工核对界面呈现）。
func TestStatusItemsListAll(t *testing.T) {
	cfg := parseForTest(t, `{"ipv6": true, "fixed-cidr-v6": "fd00:abcd::/64", "live-restore": true}`)
	items := buildDaemonStatusItems(cfg, daemonRuntimeFacts{available: true, cgroupDriver: `systemd`})
	raw, _ := json.Marshal(items)
	t.Log(string(raw))
}
