package nodeagent

import (
	"errors"
	"testing"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
)

// testMaster 合法主节点地址。
const testMaster = `http://10.0.0.1:12395`

// TestTokenLifecycle 接入令牌生命周期：
// 未配置一律拒绝 → 接入后可校验 → 错误/空令牌拒绝 → 解除接入后立即失效。
//
// 这条链就是 /api/agent/* 的 401 边界，任何一个环节放松都等于节点被裸奔接管。
func TestTokenLifecycle(t *testing.T) {
	svc := newTestService(t)

	if svc.Verify(`tok-1`) {
		t.Fatal("未接入时应拒绝任何令牌")
	}
	if view, err := svc.Self(); err != nil || view.Configured {
		t.Fatalf("未接入时 configured 应为 false，实际 %+v (err=%v)", view, err)
	}

	if err := svc.SetJoin(testMaster, `tok-1`); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	if !svc.Verify(`tok-1`) {
		t.Fatal("接入后应通过校验（缓存须与落库一致）")
	}
	if svc.Verify(`tok-2`) {
		t.Fatal("错误令牌不应通过校验")
	}
	if svc.Verify(``) {
		t.Fatal("空令牌不应通过校验")
	}
	if view, err := svc.Self(); err != nil || !view.Configured {
		t.Fatalf("接入后 configured 应为 true，实际 %+v (err=%v)", view, err)
	}

	if err := svc.SetJoin(testMaster, `   `); !errors.Is(err, berrors.ErrInvalidInput) {
		t.Fatalf("空白令牌应被拒绝，实际 %v", err)
	}

	if err := svc.Leave(); err != nil {
		t.Fatalf("解除接入失败: %v", err)
	}
	if svc.Verify(`tok-1`) {
		t.Fatal("解除接入后应拒绝原令牌（缓存须立即失效）")
	}
	if view, err := svc.Self(); err != nil || view.Configured {
		t.Fatalf("解除接入后 configured 应为 false，实际 %+v (err=%v)", view, err)
	}
}
