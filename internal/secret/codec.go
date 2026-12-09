// codec.go 凭据加解密（AES-256-GCM，统一密钥体系）。
//
// 密文格式：enc:v2:<keyid>:<base64>
//
//	key id 标识所用主密钥，便于排查「密钥不匹配」与后续轮换。
//
// 这是当前唯一被接受的格式：非空且不带该前缀的值一律视为非法密文并报错，
// 不存在明文兜底，也不存在旧版本密文兼容。
//
// 同一主密钥下按 context 派生出彼此独立的子密钥（密钥域分离），因此堡垒机凭据与
// DNS 账号凭据共用一把主密钥却不共用密钥流；调用方必须传入与加密时一致的 context。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// 各用途的密钥派生上下文（新增用途时在此登记，切勿复用既有值）
//
// #nosec G101 -- 这里全是「上下文标识串」（HKDF 的 info 参数与 KV 键前缀），
// 不含任何凭据值；gosec 按 credential / token 字样命中，属误报。
const (
	// ContextBastionCredential 堡垒机主机凭据（密码 / 私钥 / 口令）
	ContextBastionCredential = `gopanel.bastion.credential.v1`
	// ContextSSHKeyPassphrase SSH 私钥口令托管（~/.ssh 私钥的加密口令）
	ContextSSHKeyPassphrase = `gopanel.ssh.key_passphrase.v1`
	// ContextDNSAccountCredential DNS 账号凭据（AccessSecret / APIToken）
	ContextDNSAccountCredential = `gopanel.credential.credential.v1`
	// ContextDatabaseCredential 数据库管理凭据（实例密码 / 库账号密码 / TLS 证书）
	ContextDatabaseCredential = `gopanel.database.credential.v1`
	// ContextRegistryCredential Docker 镜像仓库登录密码
	ContextRegistryCredential = `gopanel.registry.credential.v1`
	// ContextHostNodeAPIKey 节点专属 API Key（主节点侧保管，随 /agent/* 的 X-Node-API-Key 头校验）
	ContextHostNodeAPIKey = `gopanel.hostnode.apikey.v1` // #nosec G101 -- 加密上下文标识，非凭据
	// ContextNodeAgentAPIKey 节点专属 API Key（子节点侧保管，校验 /api/agent/* 请求）
	//
	// 与 ContextHostNodeAPIKey 是同一枚 Key 的两端：主节点用前者加密保管，
	// 子节点用后者加密保管；域分离是硬边界，两端不得互换 context 解密。
	ContextNodeAgentAPIKey = `gopanel.nodeagent.apikey.v1` // #nosec G101 -- 加密上下文标识，非凭据
	// ContextProxyAuthUser 站点授权访问用户密码（HTTP Basic Auth，渲染 htpasswd / basic_auth 时解密）
	ContextProxyAuthUser = `gopanel.proxy.auth_user.v1`
	// ContextNodeAgentApply 子节点接入申请凭据（轮询审批结果时证明「申请是我提的」）
	ContextNodeAgentApply = `gopanel.nodeagent.apply.v1` // #nosec G101 -- 加密上下文标识，非凭据
	// ContextBackupCredential 备份账号凭据（对象存储 AccessKey / SecretKey）
	ContextBackupCredential = `gopanel.backup.credential.v1`
	// ContextAIAssistantCredential AI 助手服务商 API Key（DeepSeek / 小米 MiMo / 自定义中转）
	ContextAIAssistantCredential = `gopanel.aiassistant.credential.v1` // #nosec G101 -- 加密上下文标识，非凭据
)

// cipherPrefix 当前唯一密文格式前缀
const cipherPrefix = `enc:v2:`

// ErrDecrypt 解密失败（格式非法 / 密钥不匹配 / 密文损坏 / 主密钥不可用）
var ErrDecrypt = errors.New(`凭据解密失败（密钥不匹配或密文已损坏）`)

// Encrypt 加密凭据明文；空字符串原样返回（表示「未设置」）。
func Encrypt(plain, context string) (string, error) {
	if strings.Compare(plain, ``) == 0 {
		return ``, nil
	}
	ctx := strings.TrimSpace(context)
	if strings.Compare(ctx, ``) == 0 {
		return ``, fmt.Errorf(`%w: 未指定密钥派生上下文`, ErrDecrypt)
	}
	material, keyID := ActiveKey()
	if strings.Compare(material, ``) == 0 || strings.Compare(keyID, ``) == 0 {
		return ``, fmt.Errorf(`%w: 主密钥不可用（请配置 %s 或确保密钥文件可写）`, ErrDecrypt, EnvKey)
	}
	sealed, err := sealGCM(deriveKeyFrom(material, ctx), []byte(plain))
	if err != nil {
		return ``, err
	}
	return cipherPrefix + keyID + `:` + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密凭据；空字符串原样返回（表示「未设置」），其余必须是当前格式密文。
func Decrypt(stored, context string) (string, error) {
	if strings.Compare(stored, ``) == 0 {
		return ``, nil
	}
	if !strings.HasPrefix(stored, cipherPrefix) {
		return ``, fmt.Errorf(`%w: 不是 %s 格式的密文，请重新保存该凭据`, ErrDecrypt, cipherPrefix)
	}
	return openCipher(stored, context)
}

// openCipher 解 enc:v2:<keyid>:<body>：keyid 定位密钥，context 定位派生子密钥。
// 这里不按其它 context 试探——域分离是硬边界，用途串了就该失败。
func openCipher(stored, context string) (string, error) {
	ctx := strings.TrimSpace(context)
	if strings.Compare(ctx, ``) == 0 {
		return ``, fmt.Errorf(`%w: 未指定密钥派生上下文`, ErrDecrypt)
	}
	keyID, body := splitCipher(stored)
	if strings.Compare(keyID, ``) == 0 || strings.Compare(body, ``) == 0 {
		return ``, fmt.Errorf(`%w: 密文格式非法`, ErrDecrypt)
	}
	material, ok := KeyMaterial(keyID)
	if !ok {
		return ``, fmt.Errorf(`%w: 未找到 key id %s 对应的密钥（是否更换了密钥文件或 %s？）`,
			ErrDecrypt, keyID, EnvKey)
	}
	return openBase64GCM(deriveKeyFrom(material, ctx), body)
}

// deriveKeyFrom 用 HMAC-SHA256 从密钥材料派生 32 字节 AES 密钥。
func deriveKeyFrom(material, context string) []byte {
	mac := hmac.New(sha256.New, []byte(material))
	mac.Write([]byte(context))
	return mac.Sum(nil)[:32]
}

// splitCipher 拆出密文的 key id 与正文。
func splitCipher(stored string) (keyID, body string) {
	rest := strings.TrimPrefix(stored, cipherPrefix)
	idx := strings.Index(rest, `:`)
	if idx <= 0 || idx == len(rest)-1 {
		return ``, ``
	}
	return rest[:idx], rest[idx+1:]
}

// sealGCM AES-GCM 加密（nonce 前置拼接）。
func sealGCM(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

// openBase64GCM base64 解码后 AES-GCM 解密。
func openBase64GCM(key []byte, body string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return ``, fmt.Errorf(`%w: %v`, ErrDecrypt, err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return ``, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ``, err
	}
	if len(raw) < gcm.NonceSize() {
		return ``, ErrDecrypt
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return ``, fmt.Errorf(`%w: %v`, ErrDecrypt, err)
	}
	return string(plain), nil
}
