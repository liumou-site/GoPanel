// sm2.go SM2 登录密码加密/解密（与前端 sm-crypto 互操作）。
//
// 传输链路：前端 sm2.ts 构造 { p: 密码, e: envKey, t: 时间戳 } →
// UTF-8 Base64 → SM2 加密（C1C3C2，cipherMode=1）→ hex 输出；
// 本文件负责反向：hex 解码 → SM2 解密（C1C3C2）→ Base64 解码 →
// JSON 解析 → 校验环境密钥（UA 绑定 + 时间窗）。
//
// 环境密钥只绑定 UA 不绑定 IP：NAT 出口轮换、双栈 v4/v6 切换、
// 反向代理语义变化都会让精确 IP 校验必失配，造成持续性无法登录；
// 防重放由 envKey 与载荷的双重 10 分钟时间窗保证。
// 密钥对持久化在 data/sm2.key（0600）：重启不再更换公钥，
// 服务重启前已打开的登录页升级后仍可完成登录。
package auth

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/emmansun/gmsm/sm2"
)

// 密钥对进程内单例：持久化于 data/sm2.key（0600），重启沿用同一密钥。
var (
	sm2Once sync.Once
	sm2Priv *sm2.PrivateKey
	// sm2KeyFile 密钥落盘路径（测试可重定向到临时目录）
	sm2KeyFile = `data/sm2.key`
)

// sm2KeypairErr 加载（或首次生成并落盘）SM2 密钥对。
// 生成失败返回 error（不 panic）：由启动层 logger.Fatal 处置。
func sm2KeypairErr() (*sm2.PrivateKey, error) {
	var genErr error
	sm2Once.Do(func() {
		sm2Priv, genErr = loadOrGenerateSM2Key()
	})
	if genErr != nil {
		return nil, genErr
	}
	if sm2Priv == nil {
		return nil, fmt.Errorf("SM2 密钥不可用")
	}
	return sm2Priv, nil
}

// loadOrGenerateSM2Key 从 data/sm2.key 加载私钥；缺失或损坏时重新生成。
// 私钥只保存标量 D，公钥由曲线基点乘法恢复（sm2.PrivateKey 语义）。
func loadOrGenerateSM2Key() (*sm2.PrivateKey, error) {
	if raw, err := os.ReadFile(sm2KeyFile); err == nil {
		d := new(big.Int)
		if _, ok := d.SetString(strings.TrimSpace(string(raw)), 16); ok && d.Sign() > 0 {
			priv := new(sm2.PrivateKey)
			priv.D = d
			priv.PublicKey.Curve = sm2.P256()
			priv.PublicKey.X, priv.PublicKey.Y = priv.PublicKey.Curve.ScalarBaseMult(d.Bytes())
			if priv.PublicKey.X != nil && priv.PublicKey.Y != nil {
				return priv, nil
			}
		}
	}
	priv, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("SM2 密钥生成失败: %w", err)
	}
	if err := saveSM2KeyFile(priv); err != nil {
		return nil, err
	}
	return priv, nil
}

// saveSM2KeyFile 把私钥标量以十六进制写入 data/sm2.key（0600，目录 0700）。
func saveSM2KeyFile(priv *sm2.PrivateKey) error {
	if err := os.MkdirAll(filepath.Dir(sm2KeyFile), 0o700); err != nil {
		return fmt.Errorf("创建密钥目录失败: %w", err)
	}
	if err := os.WriteFile(sm2KeyFile, []byte(fmt.Sprintf(`%064x`, priv.D)+"\n"), 0o600); err != nil {
		return fmt.Errorf("写入 SM2 密钥文件失败: %w", err)
	}
	return nil
}

// SM2PublicKeyHex 返回公钥 X||Y 的十六进制（64 字节 = 128 字符）。
// 前端 sm2.ts 对 128 字符输入直接拼接 "04" 前缀得到非压缩点，无需服务端拼装。
// 密钥不可用时返回 error（调用方多为 HTTP handler，可回 500）。
func SM2PublicKeyHex() (string, error) {
	priv, err := sm2KeypairErr()
	if err != nil {
		return ``, err
	}
	return sm2Pad32(priv.PublicKey.X) + sm2Pad32(priv.PublicKey.Y), nil
}

// sm2Pad32 大整数转 32 字节定长十六进制。
func sm2Pad32(n *big.Int) string {
	return fmt.Sprintf("%064x", n)
}

// SM2 环境密钥相关常量。
const (
	// sm2EnvKeySep 环境密钥中 MD5 与时间戳的分隔符
	sm2EnvKeySep = `|`
	// sm2EnvKeyTTL 载荷时间戳允许的最大偏差（前后各 10 分钟）
	sm2EnvKeyTTL = 10 * time.Minute
)

// SM2EnvKey 生成环境密钥：MD5(UA) 十六进制 + 时间戳。
// 登录时按请求方 UA 重算并校验，配合双重时间窗防止密文跨端重放。
// 仅绑定 UA 不绑定 IP：NAT 出口轮换 / 双栈切换 / 反代语义变化会让
// 精确 IP 校验必失配，造成持续性无法登录。
func SM2EnvKey(ip, userAgent string) string {
	_ = ip // 兼容既有调用方签名；IP 不再参与指纹
	sum := md5.Sum([]byte(userAgent))
	return hex.EncodeToString(sum[:]) + sm2EnvKeySep + fmt.Sprintf(`%d`, time.Now().Unix())
}

// sm2Payload 前端加密载荷结构（与 sm2.ts 的 { p, e, t } 一致）。
type sm2Payload struct {
	P string `json:"p"` // 明文密码
	E string `json:"e"` // 环境密钥
	T int64  `json:"t"` // 前端时间戳（毫秒）
}

// SM2DecryptPassword 解密登录密码并校验环境密钥与时间窗。
func SM2DecryptPassword(hexCipher, ip, userAgent string, now time.Time) (string, error) {
	priv, err := sm2KeypairErr()
	if err != nil {
		return ``, err
	}
	raw, err := hex.DecodeString(hexCipher)
	if err != nil {
		return "", fmt.Errorf("SM2 密文格式错误")
	}
	// sm-crypto（前端）输出的 C1 为 X||Y 直拼（64 字节，无 04 前缀），
	// emmansun 按首字节识别前缀；统一归一化为标准非压缩格式。
	// 首字节恰为合法前缀（04/02/03/30）时无法区分是否带前缀，先按原样、
	// 失败再补 04 回退（随机数 k 每次重新生成，误判可重试）。
	plain, err := sm2DecryptWithCandidates(priv, raw)
	if err != nil {
		return "", fmt.Errorf("SM2 解密失败")
	}
	payload, err := base64.StdEncoding.DecodeString(string(plain))
	if err != nil {
		return "", fmt.Errorf("载荷解码失败")
	}
	var p sm2Payload
	if err := json.Unmarshal(payload, &p); err != nil {
		return "", fmt.Errorf("载荷解析失败")
	}
	// 环境密钥格式为 MD5(IP|UA)|时间戳（与 SM2EnvKey 一致）：
	// 比对指纹部分，并校验其时间戳与载荷 T 均未过期
	fp, ts := sm2ParseEnvKey(p.E)
	if fp != sm2EnvKeyFingerprint(ip, userAgent) {
		return "", fmt.Errorf("环境密钥不匹配")
	}
	if ts > 0 && sm2Abs(now.Unix()-ts) > int64(sm2EnvKeyTTL.Seconds()) {
		return "", fmt.Errorf("环境密钥已过期")
	}
	if p.T <= 0 || sm2Abs(now.UnixMilli()-p.T) > sm2EnvKeyTTL.Milliseconds() {
		return "", fmt.Errorf("载荷已过期")
	}
	if p.P == `` {
		return "", fmt.Errorf("密码为空")
	}
	return p.P, nil
}

// sm2EnvKeyFingerprint 计算环境密钥的 MD5(IP|UA) 部分（不含时间戳）。
func sm2EnvKeyFingerprint(ip, userAgent string) string {
	_ = ip // 与 SM2EnvKey 一致：指纹只含 UA
	sum := md5.Sum([]byte(userAgent))
	return hex.EncodeToString(sum[:])
}

// sm2Abs 绝对值（int64）。
func sm2Abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// sm2DecryptWithCandidates 按可能的 C1 编码尝试解密（详见 SM2DecryptPassword 注释）。
func sm2DecryptWithCandidates(priv *sm2.PrivateKey, raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("空密文")
	}
	candidates := [][]byte{raw}
	switch raw[0] {
	case 0x04, 0x02, 0x03, 0x30:
		candidates = append(candidates, append([]byte{0x04}, raw...))
	default:
		// sm-crypto 无前缀形式
		candidates = [][]byte{append([]byte{0x04}, raw...)}
	}
	var lastErr error
	for _, cand := range candidates {
		plain, err := sm2.Decrypt(priv, cand)
		if err == nil {
			return plain, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// sm2EnvKeyTimestamp 从环境密钥中提取时间戳（供测试/诊断使用）。
func sm2EnvKeyTimestamp(envKey string) int64 {
	_, ts := sm2ParseEnvKey(envKey)
	return ts
}

// sm2ParseEnvKey 解析环境密钥为 (指纹, 时间戳)；格式非法时返回 (原串, 0)。
func sm2ParseEnvKey(envKey string) (string, int64) {
	if i := strings.LastIndex(envKey, sm2EnvKeySep); i > 0 {
		var ts int64
		if _, err := fmt.Sscanf(envKey[i+1:], `%d`, &ts); err == nil && ts > 0 {
			return envKey[:i], ts
		}
	}
	return envKey, 0
}

// MustSM2PublicKeyHex 测试辅助：获取 SM2 公钥，失败即 panic。
// 生产路径请用返回 error 的 SM2PublicKeyHex。
func MustSM2PublicKeyHex() string {
	pub, err := SM2PublicKeyHex()
	if err != nil {
		panic(err)
	}
	return pub
}

// mustSM2Keypair 测试辅助：获取进程内 SM2 私钥，失败即 panic。
func mustSM2Keypair() *sm2.PrivateKey {
	priv, err := sm2KeypairErr()
	if err != nil {
		panic(err)
	}
	return priv
}
