package ipwhitelist

import (
	"errors"
	"strings"
	"testing"
)

// entries_test.go 白名单条目业务操作测试（临时 SQLite 存储，环境搭建复用
// ipwhitelist_test.go 的 newTestEnv）。

func TestAddAndList(t *testing.T) {
	newTestEnv(t)
	if err := Add(`192.168.1.1`, `办公室`); err != nil {
		t.Fatalf("新增单 IP 应成功: %v", err)
	}
	if err := Add(`10.0.0.0/8`, `内网段`); err != nil {
		t.Fatalf("新增 CIDR 应成功: %v", err)
	}
	entries, err := LoadEntries()
	if err != nil {
		t.Fatalf("读取白名单失败: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("应有 2 条: %d", len(entries))
	}
	if strings.Compare(entries[0].IP, `192.168.1.1`) != 0 || strings.Compare(entries[0].Remark, `办公室`) != 0 || entries[0].Created <= 0 {
		t.Fatalf("条目字段不符: %+v", entries[0])
	}
}

func TestAddValidation(t *testing.T) {
	newTestEnv(t)
	if err := Add(``, ``); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("空 IP 应返回 ErrInvalidIP: %v", err)
	}
	if err := Add(`not-an-ip`, ``); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("非法格式应返回 ErrInvalidIP: %v", err)
	}
	if err := Add(`300.1.2.3`, ``); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("越界 IP 应返回 ErrInvalidIP: %v", err)
	}
	if err := Add(`10.0.0.0/xx`, ``); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("非法 CIDR 应返回 ErrInvalidIP: %v", err)
	}
}

func TestAddDuplicate(t *testing.T) {
	newTestEnv(t)
	if err := Add(`192.168.1.1`, ``); err != nil {
		t.Fatal(err)
	}
	if err := Add(` 192.168.1.1 `, ``); !errors.Is(err, ErrDuplicateIP) {
		t.Fatalf("重复加入（含空白）应返回 ErrDuplicateIP: %v", err)
	}
}

func TestRemove(t *testing.T) {
	newTestEnv(t)
	if err := Add(`192.168.1.1`, ``); err != nil {
		t.Fatal(err)
	}
	if err := Remove(`192.168.1.1`); err != nil {
		t.Fatalf("移除存在的条目应成功: %v", err)
	}
	if err := Remove(`192.168.1.1`); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("移除不存在的条目应返回 ErrEntryNotFound: %v", err)
	}
	entries, err := LoadEntries()
	if err != nil || len(entries) != 0 {
		t.Fatalf("移除后应为空: %v %d", err, len(entries))
	}
}

func TestValidIP(t *testing.T) {
	valid := []string{`127.0.0.1`, `::1`, `10.0.0.0/8`, `2001:db8::/32`}
	invalid := []string{``, `  `, `abc`, `10.0.0.0/`, `/8`, `1.2.3.4.5`}
	for _, s := range valid {
		if !validIP(s) {
			t.Errorf("validIP(%q) 应为真", s)
		}
	}
	for _, s := range invalid {
		if validIP(s) {
			t.Errorf("validIP(%q) 应为假", s)
		}
	}
}
