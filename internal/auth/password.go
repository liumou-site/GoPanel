// password.go 密码哈希算法（bcrypt，cost=12）。
//
// 历史形态为 SHA256(salt+password) 单轮哈希，可被 GPU 高速爆破，
// 已于 2026-09 全量迁移至 bcrypt（盐由算法内嵌于哈希串，无需外部盐列）。
// 旧哈希不兼容：存量账号需通过「安装重置 / 改密」重新设置密码。
package auth

import (
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost bcrypt 计算成本（2^12 轮）。管理后台登录频次低，
// 取安全与耗时平衡值；硬件提升时可上调。
const bcryptCost = 12

// HashPassword 生成 bcrypt 密码哈希（含内嵌盐，直接落库）。
func HashPassword(password string) (string, error) {
	raw, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return ``, err
	}
	return string(raw), nil
}

// CheckPassword 校验明文密码与库中 bcrypt 哈希是否匹配。
// 哈希为空或非 bcrypt 格式（如历史遗留哈希）一律返回 false。
func CheckPassword(raw, hashed string) bool {
	if strings.Compare(hashed, ``) == 0 {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hashed), []byte(raw)) == nil
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// DummyCheckPassword 消耗与真实密码校验相同的 bcrypt 时间，避免通过响应耗时枚举用户名。
func DummyCheckPassword(raw string) {
	dummyHashOnce.Do(func() {
		hash, err := bcrypt.GenerateFromPassword([]byte(`gopanel-dummy-password-placeholder`), bcryptCost)
		if err == nil {
			dummyHash = string(hash)
		}
	})
	if strings.Compare(dummyHash, ``) != 0 {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(raw))
	}
}
