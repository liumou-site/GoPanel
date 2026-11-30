package auth

import (
	"errors"
	"testing"
)

func TestCaptchaUnavailable(t *testing.T) {
	c := NewCaptchaWithStore(nil)
	if c.Available() {
		t.Fatal("nil store 应判定为不可用")
	}
	if _, _, err := c.Generate(); !errors.Is(err, ErrCaptchaUnavailable) {
		t.Fatalf("Generate 错误 = %v, want ErrCaptchaUnavailable", err)
	}
	if got := c.VerifyDetail(`id`, `1234`); got != VerifyUnavailable {
		t.Fatalf("VerifyDetail = %v, want VerifyUnavailable", got)
	}
	var nilCaptcha *Captcha
	if nilCaptcha.Available() {
		t.Fatal("nil Captcha 应判定为不可用")
	}
	if got := nilCaptcha.VerifyDetail(`id`, `1234`); got != VerifyUnavailable {
		t.Fatalf("nil Captcha VerifyDetail = %v, want VerifyUnavailable", got)
	}
}
