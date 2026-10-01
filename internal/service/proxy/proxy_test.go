package proxy

import (
	"testing"
)

// 反向代理：绑定行解析为 JSON 数组（纯函数）。

func TestParseBinds(t *testing.T) {
	raw := `[{"upstream_id":1,"weight":2},{"upstream_id":2,"weight":1}]`
	binds, err := ParseBinds(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(binds) != 2 {
		t.Fatalf("应解析 2 条绑定，实际 %d", len(binds))
	}
	if binds[0].UpstreamId != 1 || binds[0].Weight != 2 {
		t.Fatalf("首条绑定解析错误: %+v", binds[0])
	}
}

func TestParseBindsInvalid(t *testing.T) {
	if _, err := ParseBinds("up=abc"); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
	// 空输入返回空切片而非错误
	binds, err := ParseBinds("")
	if err != nil || len(binds) != 0 {
		t.Fatalf("空输入应返回空切片: %v %v", binds, err)
	}
}
