// install_id.go 本机设备 ID 的生成与持久化。
//
// 设备 ID = license 库（cnb.cool/liuyi178/library/license）的硬件指纹：
//   - 指纹来自硬件级标识（DMI UUID / 主板序列号 / 磁盘序列号 / 网卡 MAC），
//     SHA256 组合计算（64 位十六进制），**跨重启与重装面板都稳定**——统计端
//     的幂等键不再随「重装 / --purge 清数据目录」漂移，升级次数与安装身份
//     保持连续；
//   - 落盘 data/install-id：硬件标识读取出现波动（如虚拟机换网卡）时，
//     已落盘的 ID 保持不变——宁可维持已上报身份，也不悄悄换 ID 制造噪声；
//   - 硬件标识全部不可用（精简环境读不到任何标识）时不产出 ID：
//     license 库此时返回 sha256("") 常量，直接采用会让所有该类实例共用
//     同一个 ID；返回空串让调用方跳过上报——宁可不上报，也不上报噪声。
//     不保留旧实现的随机 ID 兼容路径：旧文件中的随机 ID 视为无效，
//     首次运行按指纹重新生成。
package datashare

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cnb.cool/liuyi178/library/license"
)

// InstallIDFile 设备 ID 文件名（位于面板数据目录 data/，随 data/ 一起备份与迁移）。
const InstallIDFile = `install-id`

// DataDir 设备 ID 落盘目录（与 data/gopanel.db、data/master.key 等同级）。
const DataDir = `data`

var (
	installMu  sync.Mutex
	installVal string
	// collectFingerprint 采集并计算本机硬件指纹（64 位十六进制 SHA256）；
	// 指纹不可用（无任何硬件标识 / 采集失败）时返回空串。
	// 独立成包级变量：单测替换它即可覆盖「指纹可用 / 不可用」两条路径。
	collectFingerprint = func() string {
		fp := license.CollectFingerprint()
		if fp == nil {
			return ``
		}
		id := fp.Fingerprint()
		if isUsableFingerprint(id) {
			return id
		}
		return ``
	}
)

// emptyFingerprint license 库在「无任何硬件标识」时 Fingerprint() 的返回值
// （sha256("") 常量）：它对所有该类实例都相同，不能作为设备 ID。
var emptyFingerprint = func() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}()

// isUsableFingerprint 指纹可用性判定：非空且不是「空标识常量」。
func isUsableFingerprint(id string) bool {
	return strings.Compare(id, ``) != 0 && strings.Compare(id, emptyFingerprint) != 0
}

// InstallID 读取本机设备 ID；无有效文件时按硬件指纹生成并落盘。
//
// dir 为面板数据目录（默认 DataDir，相对工作目录，与其余 data/ 产物一致）。
// 指纹不可用或写入失败时返回空串，调用方据此跳过上报——**宁可不上报，
// 也不凭空造一个每次都变 / 所有实例相同的 ID**。返回的 ID 进程内缓存。
func InstallID(dir string) string {
	installMu.Lock()
	defer installMu.Unlock()
	if strings.Compare(installVal, ``) != 0 {
		return installVal
	}
	if strings.Compare(dir, ``) == 0 {
		return ``
	}
	path := filepath.Join(dir, InstallIDFile)
	if data, err := os.ReadFile(path); err == nil { // #nosec G304 -- 路径由面板数据目录拼出
		if id := normalizeInstallID(string(data)); strings.Compare(id, ``) != 0 {
			installVal = id
			return installVal
		}
	}
	id := collectFingerprint()
	if strings.Compare(id, ``) == 0 {
		return ``
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- data/ 目录需被面板服务账号读取；目录内 install-id 文件本身 0600
		return ``
	}
	if err := os.WriteFile(path, []byte(id), 0o600); err != nil {
		return ``
	}
	installVal = id
	return installVal
}

// normalizeInstallID 清洗读取到的设备 ID：必须是 64 位十六进制（硬件指纹）。
// 旧实现的 32 位随机 ID 与其他形态一律视为无效——首次运行按指纹重新生成。
func normalizeInstallID(raw string) string {
	id := strings.TrimSpace(raw)
	if len(id) != 64 {
		return ``
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ``
		}
	}
	return id
}
