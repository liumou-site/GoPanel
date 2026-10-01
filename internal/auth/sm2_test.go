// sm2_test.go SM2 密码加解密链路测试（模拟前端 sm2.ts 构造密文）。
package auth

import (
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm2"
)

// TestMain 把 SM2 密钥文件重定向到临时目录，避免测试污染仓库 data/ 目录。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gopanel-sm2-test")
	if err != nil {
		panic(err)
	}
	sm2KeyFile = filepath.Join(dir, "sm2.key")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// frontendEncryptParams 前端 SM2 密文构造参数（模拟 sm2.ts 的 {p,e,t} 载荷）。
type frontendEncryptParams struct {
	// pub 服务端 SM2 公钥（前端加密用）
	pub *ecdsa.PublicKey
	// password 明文密码（载荷 p）
	password string
	// envKey 环境密钥（载荷 e，MD5(IP|UA)|时间戳）
	envKey string
	// ts 前端时间戳（载荷 t，毫秒）
	ts int64
}

// frontendEncrypt 按 sm2.ts 的方式构造密文：{p,e,t} → base64 → SM2(C1C3C2) → hex。
func frontendEncrypt(t *testing.T, p frontendEncryptParams) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{`p`: p.password, `e`: p.envKey, `t`: p.ts})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(payload)
	cipher, err := sm2.Encrypt(rand.Reader, p.pub, []byte(b64), nil)
	if err != nil {
		t.Fatalf("sm2 encrypt: %v", err)
	}
	return hex.EncodeToString(cipher)
}

func TestSM2PublicKeyHexFormat(t *testing.T) {
	hexKey := MustSM2PublicKeyHex()
	if len(hexKey) != 128 {
		t.Fatalf("public key hex length = %d, want 128 (X||Y)", len(hexKey))
	}
	if !strings.ContainsAny(hexKey, "0123456789abcdef") {
		t.Fatalf("public key hex not lowercase hex")
	}
	// 与私钥点坐标一致
	priv := mustSM2Keypair()
	if fmt.Sprintf("%064x", priv.PublicKey.X)+fmt.Sprintf("%064x", priv.PublicKey.Y) != hexKey {
		t.Fatalf("public key hex mismatch private key point")
	}
}

func TestSM2EnvKey(t *testing.T) {
	ip, ua := `203.0.113.10`, `Mozilla/5.0 Test`
	k1 := SM2EnvKey(ip, ua)
	if !strings.HasPrefix(k1, sm2EnvKeyFingerprint(ip, ua)+`|`) {
		t.Fatalf("env key missing fingerprint prefix: %s", k1)
	}
	if sm2EnvKeyTimestamp(k1) == 0 {
		t.Fatalf("env key missing timestamp: %s", k1)
	}
	// 换 IP 指纹必须相同（IP 不参与绑定：NAT 轮换 / 双栈切换 / 反代下
	// ClientIP 语义变化不应导致持续无法登录）
	if sm2EnvKeyFingerprint(`203.0.113.11`, ua) != sm2EnvKeyFingerprint(ip, ua) {
		t.Fatalf("fingerprint should be identical when only ip changes")
	}
	// 换 UA 指纹必须不同
	if sm2EnvKeyFingerprint(ip, `UA-B`) == sm2EnvKeyFingerprint(ip, ua) {
		t.Fatalf("fingerprint should differ when ua changes")
	}
}

func TestSM2DecryptRoundtrip(t *testing.T) {
	priv := mustSM2Keypair()
	pub := &priv.PublicKey
	password := `Admin@2026!`
	ip, ua := `203.0.113.10`, `Mozilla/5.0 GoPanel`
	now := time.Now()

	envKey := SM2EnvKey(ip, ua)
	cipher := frontendEncrypt(t, frontendEncryptParams{pub: pub, password: password, envKey: envKey, ts: now.UnixMilli()})

	got, err := SM2DecryptPassword(cipher, ip, ua, now)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != password {
		t.Fatalf("password mismatch: got %q want %q", got, password)
	}
}

func TestSM2DecryptRejectsWrongEnv(t *testing.T) {
	priv := mustSM2Keypair()
	pub := &priv.PublicKey
	password := `Admin@2026!`
	now := time.Now()

	envKey := SM2EnvKey(`203.0.113.10`, `UA-A`)
	cipher := frontendEncrypt(t, frontendEncryptParams{pub: pub, password: password, envKey: envKey, ts: now.UnixMilli()})

	// 请求方 IP 不同 → 仍应通过（IP 不参与绑定）
	if got, err := SM2DecryptPassword(cipher, `203.0.113.99`, `UA-A`, now); err != nil || got != password {
		t.Fatalf("IP 变化不应影响解密: %v %q", err, got)
	}
	// UA 不同 → 不匹配
	if _, err := SM2DecryptPassword(cipher, `203.0.113.10`, `UA-B`, now); err == nil {
		t.Fatalf("expected ua mismatch error")
	}
}

func TestSM2DecryptRejectsStale(t *testing.T) {
	priv := mustSM2Keypair()
	pub := &priv.PublicKey
	password := `Admin@2026!`
	ip, ua := `203.0.113.10`, `Mozilla/5.0 GoPanel`
	now := time.Now()

	envKey := SM2EnvKey(ip, ua)
	// 载荷时间戳为 1 小时前 → 过期
	old := now.Add(-time.Hour)
	cipher := frontendEncrypt(t, frontendEncryptParams{pub: pub, password: password, envKey: envKey, ts: old.UnixMilli()})

	if _, err := SM2DecryptPassword(cipher, ip, ua, now); err == nil {
		t.Fatalf("expected stale payload error")
	}
}

func TestSM2DecryptRejectsGarbage(t *testing.T) {
	if _, err := SM2DecryptPassword(`not-hex`, `ip`, `ua`, time.Now()); err == nil {
		t.Fatalf("expected hex decode error")
	}
	if _, err := SM2DecryptPassword(`deadbeef`, `ip`, `ua`, time.Now()); err == nil {
		t.Fatalf("expected sm2 decrypt error")
	}
}

// TestSM2KeyPersistence 密钥对持久化：重启（重置单例后）沿用同一私钥，
// 且密钥文件权限为 0600（POSIX 权限语义，Windows 不校验）。
func TestSM2KeyPersistence(t *testing.T) {
	first, err := sm2KeypairErr()
	if err != nil {
		t.Fatalf("首次生成失败: %v", err)
	}
	info, err := os.Stat(sm2KeyFile)
	if err != nil {
		t.Fatalf("密钥文件未落盘: %v", err)
	}
	if runtime.GOOS != `windows` && info.Mode().Perm() != 0o600 {
		t.Fatalf("密钥文件权限 = %v, 期望 0600", info.Mode().Perm())
	}

	// 模拟重启：重置单例后再次加载，私钥标量必须一致
	sm2Once = sync.Once{}
	sm2Priv = nil
	second, err := sm2KeypairErr()
	if err != nil {
		t.Fatalf("重启后加载失败: %v", err)
	}
	if first.D.Cmp(second.D) != 0 {
		t.Fatal("重启后私钥应与落盘密钥一致")
	}

	// 损坏的密钥文件 → 自动重新生成，不再返回损坏内容
	if err := os.WriteFile(sm2KeyFile, []byte("not-hex"), 0o600); err != nil {
		t.Fatal(err)
	}
	sm2Once = sync.Once{}
	sm2Priv = nil
	repaired, err := sm2KeypairErr()
	if err != nil {
		t.Fatalf("损坏文件应自动重新生成: %v", err)
	}
	if repaired.D.Cmp(first.D) == 0 {
		t.Fatal("损坏后重新生成的密钥应为新密钥")
	}
}
