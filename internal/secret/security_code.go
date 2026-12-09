// security_code.go 安全码摘要（本地门禁用，与凭据加密共用主密钥但独立 context）。
//
// 摘要 = 以 contextSecurityCode 派生子密钥，对「盐|安全码」做固定轮数 HMAC 迭代。
// 主密钥不可用时直接报错，不做任何降级摘要。
package secret

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

const (
	// contextSecurityCode 安全码摘要的密钥派生上下文（勿改，改了既有安全码全部失效）
	contextSecurityCode = `gopanel.bastion.securitycode.v1`
	// codeHashIterations 安全码哈希迭代次数（PBKDF2 风格的手工迭代，避免引入额外依赖）
	codeHashIterations = 20000
	// saltBytes 盐长度（字节）
	saltBytes = 16
)

// GenerateSalt 生成随机盐（base64）。
func GenerateSalt() (string, error) {
	buf := make([]byte, saltBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// HashSecurityCode 以盐 + 迭代 HMAC 计算安全码摘要；主密钥不可用时返回错误。
func HashSecurityCode(code, salt string) (string, error) {
	material, _ := ActiveKey()
	if strings.Compare(material, ``) == 0 {
		return ``, fmt.Errorf(`安全码摘要失败: 主密钥不可用（请配置 %s 或确保密钥文件可写）`, EnvKey)
	}
	sum := []byte(salt + `|` + code)
	key := deriveKeyFrom(material, contextSecurityCode)
	for i := 0; i < codeHashIterations; i++ {
		mac := hmac.New(sha256.New, key)
		mac.Write(sum)
		key = mac.Sum(nil)
	}
	return base64.StdEncoding.EncodeToString(key), nil
}

// VerifySecurityCode 常量时间比对安全码；参数不完整或摘要不可计算时返回 false。
func VerifySecurityCode(code, salt, hash string) bool {
	if strings.Compare(code, ``) == 0 || strings.Compare(salt, ``) == 0 || strings.Compare(hash, ``) == 0 {
		return false
	}
	got, err := HashSecurityCode(code, salt)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(got), []byte(hash))
}
