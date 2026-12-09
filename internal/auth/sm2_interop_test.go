// sm2_interop_test.go 与前端 sm-crypto 的跨库互操作验证（C1C3C2 模式）。
//
// 前置条件：本机装有 node 与 sm-crypto（测试自动跳过，不影响常规测试）。
package auth

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestSM2InteropWithSMCrypto 用 node + sm-crypto 按 sm2.ts 的方式加密，
// 再走 SM2DecryptPassword 解密，验证两端 C1C3C2 格式与载荷结构完全一致。
func TestSM2InteropWithSMCrypto(t *testing.T) {
	if _, err := exec.LookPath(`node`); err != nil {
		t.Skip(`node 不可用，跳过跨库互操作验证`)
	}
	smCrypto := smCryptoModulePath(t)
	if strings.Compare(smCrypto, ``) == 0 {
		t.Skip(`sm-crypto 未安装，跳过跨库互操作验证`)
	}

	pubHex := MustSM2PublicKeyHex()
	ua := `Mozilla/5.0 GoPanel-Interop`
	password := `Interop@2026!`

	script := fmt.Sprintf(`
const crypto = require("crypto");
const { sm2 } = require(%q);
const ua = %q;
const envKey = crypto.createHash("md5").update(ua).digest("hex") + "|" + Math.floor(Date.now()/1000);
const payload = Buffer.from(JSON.stringify({p: %q, e: envKey, t: Date.now()}), "utf8").toString("base64");
const pub = "04" + %q;
const cipher = sm2.doEncrypt(payload, pub, 1);
console.log(cipher);
`, smCrypto, ua, password, pubHex)

	out, err := exec.Command(`node`, `-e`, script).Output()
	if err != nil {
		t.Fatalf(`node 执行失败: %v`, err)
	}
	cipherHex := strings.TrimSpace(string(out))
	if strings.Compare(cipherHex, ``) == 0 {
		t.Fatalf(`node 未输出密文`)
	}

	got, err := SM2DecryptPassword(cipherHex, ua, time.Now())
	if err != nil {
		t.Fatalf(`sm-crypto 密文解密失败: %v`, err)
	}
	if strings.Compare(got, password) != 0 {
		t.Fatalf(`密码不一致: got %q want %q`, got, password)
	}
}

// smCryptoModulePath 查找 sm-crypto 模块路径；找不到返回空串。
func smCryptoModulePath(t *testing.T) string {
	t.Helper()
	// 常见位置：仓库前端 node_modules 或用户缓存
	candidates := []string{
		`D:\code\cnb\GoPanel\frontend\management\node_modules\sm-crypto`,
		`C:\Users\liumo\AppData\Local\Temp\gopanel-smcrypto\node_modules\sm-crypto`,
	}
	for _, p := range candidates {
		if out, err := exec.Command(`node`, `-e`, `require(process.argv[1]); console.log("ok")`, p).CombinedOutput(); err == nil && strings.Contains(string(out), `ok`) {
			return p
		}
	}
	return ``
}
