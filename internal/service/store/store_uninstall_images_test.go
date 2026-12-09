package service

import (
	"strings"
	"testing"
)

// TestParseStoreComposeImages 镜像清单解析：去重，空镜像 / 未解析变量占位跳过
func TestParseStoreComposeImages(t *testing.T) {
	out := `{
		"name": "demo",
		"services": {
			"web":   {"image": "nginx:1.27"},
			"api":   {"image": "nginx:1.27"},
			"db":    {"image": ""},
			"worker": {"image": "${REG}/app"}
		}
	}`
	images, err := parseStoreComposeImages(out)
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if len(images) != 1 || strings.Compare(images[0], `nginx:1.27`) != 0 {
		t.Fatalf(`镜像清单不符: %v`, images)
	}
}

// TestParseStoreComposeImagesBadJSON 非法输出返回错误
func TestParseStoreComposeImagesBadJSON(t *testing.T) {
	if _, err := parseStoreComposeImages(`not json`); err == nil {
		t.Fatal(`非法 JSON 应返回错误`)
	}
}
