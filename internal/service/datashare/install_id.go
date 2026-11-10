// install_id.go 本机安装 ID 的生成与持久化。
//
// 安装 ID 是**随机 UUID**（不是主机名、MAC、机器码的派生）：
//   - 统计端只用它做幂等去重——同一台机器重复上报算一次安装；
//   - 与主机信息无关，重装面板会换新 ID（符合「安装次数」的语义）；
//   - 存放在数据目录而不是数据库里：数据库迁移 / 换库不改变安装身份。
package datashare

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// InstallIDFile 安装 ID 文件名（位于面板数据目录 data/，随 data/ 一起备份与迁移）。
const InstallIDFile = `install-id`

// DataDir 安装 ID 落盘目录（与 data/gopanel.db、data/master.key 等同级）。
const DataDir = `data`

var (
	installMu  sync.Mutex
	installVal string
)

// InstallID 读取本机安装 ID；文件不存在时生成并落盘。
//
// dir 为面板数据目录（默认 DataDir，相对工作目录，与其余 data/ 产物一致）。
// 生成或写入失败时返回空串，
// 调用方据此跳过上报——**宁可不上报，也不凭空造一个每次都变的 ID**
// （那会把排行榜变成噪声）。返回的 ID 进程内缓存。
func InstallID(dir string) string {
	installMu.Lock()
	defer installMu.Unlock()
	if installVal != `` {
		return installVal
	}
	if dir == `` {
		return ``
	}
	path := filepath.Join(dir, InstallIDFile)
	if data, err := os.ReadFile(path); err == nil { // #nosec G304 -- 路径由面板数据目录拼出
		if id := normalizeInstallID(string(data)); id != `` {
			installVal = id
			return installVal
		}
	}
	id, err := newInstallID()
	if err != nil {
		return ``
	}
	if err = os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- data/ 目录需被容器内非 root 组件读取；目录内 install_id 文件本身 0600
		return ``
	}
	if err = os.WriteFile(path, []byte(id), 0o600); err != nil {
		return ``
	}
	installVal = id
	return installVal
}

// newInstallID 生成 32 位十六进制的随机 ID（128 bit 随机，无连字符便于入 URL）。
func newInstallID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ``, err
	}
	return hex.EncodeToString(buf), nil
}

// normalizeInstallID 清洗读取到的安装 ID（去空白、校验长度与字符集）。
func normalizeInstallID(raw string) string {
	id := strings.TrimSpace(raw)
	if len(id) < 16 || len(id) > 64 {
		return ``
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') && r != '-' {
			return ``
		}
	}
	return id
}
