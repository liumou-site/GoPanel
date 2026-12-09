// keyfile.go 主密钥解析、key id 与密钥文件管理。
//
// 主密钥按以下优先级解析：
//  1. 环境变量 GOPANEL_BASTION_KEY（推荐：由容器编排 / 服务配置注入）；
//  2. 密钥文件 data/master.key（0600 权限；首次启动自动生成 32 字节随机密钥）。
//
// 两者都没有则视为密钥不可用：加解密直接报错，不存在任何可预测兜底密钥。
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// EnvKey 主密钥环境变量名
	EnvKey = `GOPANEL_BASTION_KEY`
	// DefaultKeyFile 主密钥落盘路径
	DefaultKeyFile = `data/master.key`
	// keyFileMode 密钥文件权限（仅属主可读写）
	keyFileMode = 0o600
	// keyDirMode 密钥目录权限
	keyDirMode = 0o700
	// keyMaterialBytes 自动生成的密钥字节数
	keyMaterialBytes = 32
)

// keyState 当前生效的主密钥
type keyState struct {
	// material 主密钥明文材料（hex）
	material string
	// id 密钥标识（SHA-256 前 8 字节 hex，用于轮换与旧密文解密）
	id string
	// err 密钥解析失败时的错误（成功时为 nil）
	err error
}

var (
	keyMu    sync.RWMutex
	keys     = map[string]string{} // keyID -> 密钥材料
	active   keyState
	keysInit bool
	keyFile  = DefaultKeyFile
)

// SetKeyFile 覆盖密钥文件路径并重置密钥缓存（仅供测试与自定义部署使用）。
func SetKeyFile(path string) {
	keyMu.Lock()
	keyFile = strings.TrimSpace(path)
	keysInit = false
	keys = map[string]string{}
	active = keyState{}
	keyMu.Unlock()
}

// resetKeys 清空密钥缓存，模拟进程重启（仅供测试使用）。
func resetKeys() { //nolint:unused // 仅供单元测试使用
	keyMu.Lock()
	keysInit = false
	keys = map[string]string{}
	active = keyState{}
	keyMu.Unlock()
}

// KeyFilePath 当前密钥文件路径。
func KeyFilePath() string {
	keyMu.RLock()
	defer keyMu.RUnlock()
	return keyFile
}

// EnsureMasterKey 显式初始化主密钥（服务启动时调用，失败即返回可读错误）。
func EnsureMasterKey() error {
	resolveKeys()
	keyMu.RLock()
	defer keyMu.RUnlock()
	return active.err
}

// ActiveKey 返回当前主密钥材料与其 key id；主密钥不可用时两者均为空串。
func ActiveKey() (material, id string) {
	resolveKeys()
	keyMu.RLock()
	defer keyMu.RUnlock()
	return active.material, active.id
}

// KeyMaterial 按 key id 取密钥材料。
func KeyMaterial(id string) (string, bool) {
	resolveKeys()
	keyMu.RLock()
	defer keyMu.RUnlock()
	m, ok := keys[id]
	return m, ok
}

// RegisterKey 注册一把额外密钥并返回其 key id（轮换密钥时先登记旧密钥，
// 已存在的密文仍可解密，直到数据全部重新加密为止）。
func RegisterKey(material string) string {
	m := strings.TrimSpace(material)
	if strings.Compare(m, ``) == 0 {
		return ``
	}
	resolveKeys()
	id := keyIDOf(m)
	keyMu.Lock()
	keys[id] = m
	keyMu.Unlock()
	return id
}

// resolveKeys 解析主密钥（幂等，仅在首次或密钥文件变更后执行）。
func resolveKeys() {
	keyMu.Lock()
	defer keyMu.Unlock()
	if keysInit {
		return
	}
	keysInit = true
	keys = map[string]string{}
	active = keyState{}

	if m := strings.TrimSpace(os.Getenv(EnvKey)); strings.Compare(m, ``) != 0 {
		active = keyState{material: m, id: keyIDOf(m)}
		keys[active.id] = m
		return
	}
	material, err := loadOrCreateKeyFile(keyFile)
	if err != nil {
		active = keyState{err: err}
		return
	}
	active = keyState{material: material, id: keyIDOf(material)}
	keys[active.id] = material
}

// keyIDOf 由密钥材料派生 key id（SHA-256 前 8 字节 hex，不泄露密钥本身）。
func keyIDOf(material string) string {
	sum := sha256.Sum256([]byte(material))
	return hex.EncodeToString(sum[:8])
}

// loadOrCreateKeyFile 读取密钥文件；文件不存在时生成随机密钥并落盘（0600）。
func loadOrCreateKeyFile(path string) (string, error) {
	p := strings.TrimSpace(path)
	if strings.Compare(p, ``) == 0 {
		return ``, fmt.Errorf(`凭据主密钥文件路径未配置`)
	}
	// #nosec G304 -- 路径为密钥文件（面板配置目录内固定文件名）
	data, err := os.ReadFile(p)
	if err == nil {
		if m := strings.TrimSpace(string(data)); strings.Compare(m, ``) != 0 {
			return m, nil
		}
		return ``, fmt.Errorf(`凭据主密钥文件 %s 内容为空`, p)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return ``, fmt.Errorf(`读取凭据主密钥文件 %s 失败: %w`, p, err)
	}
	buf := make([]byte, keyMaterialBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, fmt.Errorf(`生成凭据主密钥失败: %w`, err)
	}
	material := hex.EncodeToString(buf)
	if dir := filepath.Dir(p); strings.Compare(dir, ``) != 0 && strings.Compare(dir, `.`) != 0 {
		if err := os.MkdirAll(dir, keyDirMode); err != nil {
			return ``, fmt.Errorf(`创建凭据密钥目录 %s 失败: %w`, dir, err)
		}
	}
	if err := os.WriteFile(p, []byte(material+"\n"), keyFileMode); err != nil {
		return ``, fmt.Errorf(`写入凭据主密钥文件 %s 失败: %w`, p, err)
	}
	return material, nil
}
