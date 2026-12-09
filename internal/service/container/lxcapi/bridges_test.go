package lxcapi

import (
	"strings"
	"testing"
)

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
