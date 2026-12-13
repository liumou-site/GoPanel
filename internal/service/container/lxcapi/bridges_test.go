package lxcapi

import (
	"strings"
	"testing"
)

// TestHostNetworkInterfacesReadable 宿主网卡探测不应报错，且桥/物理类型合法。
func TestHostNetworkInterfacesReadable(t *testing.T) {
	interfaces, err := HostNetworkInterfaces()
	if err != nil {
		t.Fatalf(`读取宿主网卡失败: %v`, err)
	}
	for _, item := range interfaces {
		if strings.Compare(item.Name, ``) == 0 {
			t.Fatalf(`网卡名为空: %+v`, item)
		}
		if item.Kind != `bridge` && item.Kind != `physical` {
			t.Fatalf(`网卡类型非法: %+v`, item)
		}
		if item.ContainerCount != len(item.Containers) {
			t.Fatalf(`容器计数与名单不一致: %+v`, item)
		}
	}
	t.Logf(`宿主网卡 %d 个`, len(interfaces))
	for _, item := range interfaces {
		t.Logf(`%s kind=%s ipv4=%v 默认路由=%v 推荐=%v`, item.Name, item.Kind, item.IPv4, item.DefaultRoute, item.Recommended)
	}
}

// TestHostBridgesReadable 宿主机桥探测至少不应报错；桥列表允许为空（纯 Docker 主机）。
func TestHostBridgesReadable(t *testing.T) {
	bridges, err := HostBridges()
	if err != nil {
		t.Fatalf(`读取宿主机桥失败: %v`, err)
	}
	for _, b := range bridges {
		if strings.Compare(b.Name, ``) == 0 {
			t.Fatalf(`桥名为空: %+v`, b)
		}
		if b.ContainerCount != len(b.Containers) {
			t.Fatalf(`容器计数与名单不一致: %+v`, b)
		}
	}
	t.Logf(`宿主桥 %d 个`, len(bridges))
	for _, b := range bridges {
		t.Logf(`%s state=%s mtu=%d ipv4=%v 容器=%d 默认路由=%v`, b.Name, b.State, b.MTU, b.IPv4, b.ContainerCount, b.DefaultRoute)
	}
}
