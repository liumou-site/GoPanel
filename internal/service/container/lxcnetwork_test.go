package container

import (
	"strings"
	"testing"
)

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
