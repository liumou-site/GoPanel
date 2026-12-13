package container

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestListLXCNetworkInterfacesAtTarget 宿主网卡应归类为 bridge / physical，
// 并补齐 LXC 引擎归属；列表允许为空（没有可用网卡的测试机）。
func TestListLXCNetworkInterfacesAtTarget(t *testing.T) {
	rows, err := listLXCNetworkInterfacesAtTarget(EngineTarget{Kind: settingsdata.KindLXC})
	if err != nil {
		t.Fatalf(`读取宿主网卡失败: %v`, err)
	}
	for _, row := range rows {
		if strings.Compare(row.Name, ``) == 0 {
			t.Fatalf(`网卡名为空: %+v`, row)
		}
		if row.Kind != `bridge` && row.Kind != `physical` {
			t.Fatalf(`网卡类型非法: %+v`, row)
		}
		if strings.Compare(row.Engine, settingsdata.KindLXC) != 0 {
			t.Fatalf(`引擎归属错误: %+v`, row)
		}
	}
	t.Logf(`宿主网卡 %d 个`, len(rows))
}

// TestListLXCBridgeItems 桥接口应映射成 driver=bridge、scope=host 的网络项，
// 且只读视图不伪造 Docker 语义字段（无 overlay / 无 swarm 作用域）。
func TestListLXCBridgeItems(t *testing.T) {
	items, err := listLXCBridgeItems()
	if err != nil {
		t.Fatalf(`读取宿主机桥失败: %v`, err)
	}
	for _, item := range items {
		if strings.Compare(item.Driver, `bridge`) != 0 || strings.Compare(item.Scope, `host`) != 0 {
			t.Fatalf(`桥项驱动/作用域不符: %+v`, item)
		}
		if strings.Compare(item.ID, item.Name) != 0 || strings.Compare(item.Name, ``) == 0 {
			t.Fatalf(`桥项 ID 应与名称一致: %+v`, item)
		}
		if item.ContainerCount < 0 {
			t.Fatalf(`容器计数不应为负: %+v`, item)
		}
	}
	t.Logf(`桥接口 %d 个`, len(items))
	for _, item := range items {
		t.Logf(`%s subnets=%v containers=%d builtin=%v`, item.Name, item.Subnets, item.ContainerCount, item.Builtin)
	}
}
