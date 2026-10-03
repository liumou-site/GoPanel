package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// permissionsBlockTOML 应用描述的 [permissions] 声明段
const permissionsBlockTOML = `
[permissions]
host_network  = true
cap_add       = ["NET_RAW", "NET_ADMIN"]
system_files  = ["/etc/machine-id"]
description   = "需要 host 网络做 ARP 扫描"
`

// permissionsSpecTOML 含 [permissions] 的应用描述模板（%s 为权限声明段）
const permissionsSpecTOML = `
schema   = "gopanel.store/v1"
ident    = "ipam-demo"
name     = "IpamDemo"
version  = "1.0.0"
category = "网络"

compose = """
services:
  demo:
    image: demo:1
"""
%s
`

// 声明了 [permissions] 的应用视图应输出 permissions（列表为 [] 或非空数组，不能是
// null）；未声明的应用整体省略 permissions 字段（值类型会恒输出空对象，前端会
// 误判为已声明特殊权限并渲染确认提示，读取 null.length 直接白屏）
func TestStoreAppViewPermissionsOmittedWhenEmpty(t *testing.T) {
	spec, err := ParseStoreApp([]byte(fmt.Sprintf(permissionsSpecTOML, permissionsBlockTOML)))
	if err != nil {
		t.Fatalf(`解析应用描述失败: %v`, err)
	}
	if !spec.Permissions.Visible() {
		t.Fatalf(`声明的特殊权限应可见`)
	}
	data, err := json.Marshal(&StoreAppView{Permissions: spec.Permissions.Ptr()})
	if err != nil {
		t.Fatalf(`序列化视图失败: %v`, err)
	}
	jsonText := string(data)
	if !strings.Contains(jsonText, `"permissions"`) {
		t.Fatalf(`声明了特殊权限的应用应输出 permissions 字段: %s`, jsonText)
	}
	if strings.Contains(jsonText, `"cap_add":null`) || strings.Contains(jsonText, `"system_files":null`) {
		t.Fatalf(`权限列表不应序列化为 null: %s`, jsonText)
	}

	plain, err := ParseStoreApp([]byte(strings.ReplaceAll(permissionsSpecTOML, "%s", "")))
	if err != nil {
		t.Fatalf(`解析无权限描述失败: %v`, err)
	}
	if plain.Permissions.Visible() {
		t.Fatalf(`未声明特殊权限的应用不应可见`)
	}
	if ptr := plain.Permissions.Ptr(); ptr != nil {
		t.Fatalf(`空权限的 Ptr 应返回 nil`)
	}
	data, err = json.Marshal(&StoreAppView{Permissions: plain.Permissions.Ptr()})
	if err != nil {
		t.Fatalf(`序列化空权限视图失败: %v`, err)
	}
	if strings.Contains(string(data), `permissions`) {
		t.Fatalf(`未声明特殊权限的应用不应输出 permissions 字段: %s`, data)
	}
}

// normalizeStorePermissions 对 nil 输入也应返回 [] 而非 nil 列表（JSON []）
func TestNormalizeStorePermissionsNilRaw(t *testing.T) {
	perm := normalizeStorePermissions(nil)
	if perm.CapAdd == nil || perm.SystemFiles == nil {
		t.Fatalf(`nil 输入的权限列表应初始化为空切片，got cap_add=%#v system_files=%#v`, perm.CapAdd, perm.SystemFiles)
	}
	data, err := json.Marshal(perm)
	if err != nil {
		t.Fatalf(`序列化失败: %v`, err)
	}
	if strings.Contains(string(data), `null`) {
		t.Fatalf(`空权限不应序列化出 null: %s`, data)
	}
}
