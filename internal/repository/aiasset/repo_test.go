package aiasset

import (
	"testing"
	"time"
)

func TestNow(t *testing.T) {
	before := time.Now().Unix()
	got := now()
	after := time.Now().Unix()
	if got == 0 {
		t.Fatal("now() 不应返回 0")
	}
	if int64(got) < before || int64(got) > after {
		t.Fatalf("now() = %d，不在调用时间窗 [%d,%d] 内", got, before, after)
	}
}

func TestNew(t *testing.T) {
	if New() == nil {
		t.Fatal("New() 应返回非 nil 的 Repo")
	}
}
