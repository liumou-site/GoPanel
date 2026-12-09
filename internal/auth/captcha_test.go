package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/mojocn/base64Captcha"
)

// newCaptchaWithIsolatedStore 用独立的内存 store 构造验证码服务。
// 默认 store 是包级共享的：用例之间会互相消费同一个 ID，导致结果不稳定。
func newCaptchaWithIsolatedStore() *Captcha {
	c := NewCaptcha()
	c.store = base64Captcha.NewMemoryStore(10, 10*time.Minute)
	return c
}

// captchaAnswer 读出生成时写入 store 的答案（clear=false 不消费）。
func captchaAnswer(t *testing.T, c *Captcha, id string) string {
	t.Helper()
	answer := c.store.Get(id, false)
	if strings.Compare(answer, ``) == 0 {
		t.Fatalf("验证码答案未写入 store：id=%s", id)
	}
	return answer
}

func TestVerifyDetailNoCode(t *testing.T) {
	c := newCaptchaWithIsolatedStore()
	id, _, err := c.Generate()
	if err != nil {
		t.Fatalf("生成验证码失败: %v", err)
	}
	if got := c.VerifyDetail(id, `   `); got != VerifyNoCode {
		t.Fatalf("未填验证码应返回 VerifyNoCode，实际 %v", got)
	}
	// 漏填不消费 ID：补填后仍应通过
	if got := c.VerifyDetail(id, captchaAnswer(t, c, id)); got != VerifyOK {
		t.Fatalf("漏填后补填应通过，实际 %v", got)
	}
}

func TestVerifyDetailExpired(t *testing.T) {
	c := newCaptchaWithIsolatedStore()
	if got := c.VerifyDetail(`no-such-id`, `1234`); got != VerifyExpired {
		t.Fatalf("不存在的 ID 应返回 VerifyExpired，实际 %v", got)
	}
}

func TestVerifyDetailMismatchThenExpired(t *testing.T) {
	c := newCaptchaWithIsolatedStore()
	id, _, err := c.Generate()
	if err != nil {
		t.Fatalf("生成验证码失败: %v", err)
	}
	answer := captchaAnswer(t, c, id)
	if got := c.VerifyDetail(id, wrongAnswer(answer)); got != VerifyMismatch {
		t.Fatalf("错误答案应返回 VerifyMismatch，实际 %v", got)
	}
	// 一次性语义：无论对错，该 ID 都不能再被使用
	if got := c.VerifyDetail(id, answer); got != VerifyExpired {
		t.Fatalf("已消费的 ID 应返回 VerifyExpired，实际 %v", got)
	}
}

func TestVerifyDetailOK(t *testing.T) {
	c := newCaptchaWithIsolatedStore()
	id, _, err := c.Generate()
	if err != nil {
		t.Fatalf("生成验证码失败: %v", err)
	}
	if got := c.VerifyDetail(id, captchaAnswer(t, c, id)); got != VerifyOK {
		t.Fatalf("正确答案应返回 VerifyOK，实际 %v", got)
	}
	if c.Verify(id, `0000`) {
		t.Fatal("已消费的 ID 不应再通过 Verify")
	}
}

// wrongAnswer 把答案末位替换成另一个数字（当前字符集为纯数字）。
func wrongAnswer(answer string) string {
	if strings.Compare(answer, ``) == 0 {
		return `0`
	}
	repl := byte('0')
	if answer[len(answer)-1] == '0' {
		repl = '1'
	}
	return answer[:len(answer)-1] + string(repl)
}
