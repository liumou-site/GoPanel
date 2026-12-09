// persist.go 路由与策略路由的持久化（写入系统网络配置）。
//
// 为什么不用 `ip route save`：那套是「导出/恢复整表」的快照机制，
// 与运行时表耦合，恢复时会连内核自动生成的路由一起覆盖，反而更危险。
// 面板选择显式落盘到 systemd-networkd 的 networkd-dispatcher 兼容配置目录：
//
//	/etc/systemd/network/gopanel-route-{ipv4,ipv6}.network.d/
//
// 落盘时机与方式：
//   - 只增删面板自己写的那一行（按目标 + 网关 + 网卡精确匹配），不整文件重写；
//   - 原子写回（临时文件 + rename），写坏文件即断网这件事不能赌；
//   - 目录不存在（非 systemd-networkd 环境）时明确报错，让用户知道持久化未生效。
package route

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 持久化落点（systemd-networkd 的 drop-in 目录；面板一个地址族一个文件）。
const (
	networkdDir     = `/etc/systemd/network`
	routeFilePrefix = `gopanel-route-`
	// routeHeader 文件头注释（标识由面板生成，手工编辑的注释不会被误删）
	routeHeader = `# 由 GoPanel 路由管理生成（每行一条静态路由 / 策略路由，请勿手工调整格式）`
	// policySection 策略路由段落标记（与静态路由同文件、分段存放）
	policySection = `# --- policy rules ---`
)

// routeFilePath 返回指定地址族的持久化文件路径。
func routeFilePath(family string) string {
	return filepath.Join(networkdDir, routeFilePrefix+normalizeFamily(family)+`.network`)
}

// persistRoute 把一条静态路由写入系统配置（幂等：已存在则跳过）。
func persistRoute(req *routedata.CreateRequest) error {
	path := routeFilePath(req.Family)
	lines, err := readRouteFile(path)
	if err != nil {
		return err
	}
	entry := routeEntry(req)
	if containsLine(lines, entry) {
		return nil
	}
	lines = insertBeforePolicySection(lines, entry)
	if err := writeRouteFile(path, lines); err != nil {
		return err
	}
	logger.Info(`路由已写入系统配置`, zap.String(`path`, path), zap.String(`entry`, entry))
	return nil
}

// unpersistRoute 从系统配置移除一条静态路由（不存在则视为成功）。
func unpersistRoute(req *routedata.DeleteRequest) error {
	path := routeFilePath(req.Family)
	lines, err := readRouteFile(path)
	if err != nil {
		return err
	}
	entry := deleteRouteEntry(req)
	next, removed := removeLine(lines, entry)
	if !removed {
		return nil
	}
	if err = writeRouteFile(path, next); err != nil {
		return err
	}
	logger.Info(`路由已从系统配置移除`, zap.String(`path`, path), zap.String(`entry`, entry))
	return nil
}

// persistPolicy 把一条策略路由写入系统配置（幂等）。
func persistPolicy(req *routedata.PolicyCreateRequest) error {
	path := routeFilePath(req.Family)
	lines, err := readRouteFile(path)
	if err != nil {
		return err
	}
	entry := policyEntry(req)
	if containsLine(lines, entry) {
		return nil
	}
	lines = appendPolicyLine(lines, entry)
	if err := writeRouteFile(path, lines); err != nil {
		return err
	}
	logger.Info(`策略路由已写入系统配置`, zap.String(`path`, path), zap.String(`entry`, entry))
	return nil
}

// unpersistPolicy 从系统配置移除一条策略路由（不存在则视为成功）。
func unpersistPolicy(req *routedata.PolicyDeleteRequest) error {
	path := routeFilePath(req.Family)
	lines, err := readRouteFile(path)
	if err != nil {
		return err
	}
	entry := deletePolicyEntry(req)
	next, removed := removeLine(lines, entry)
	if !removed {
		return nil
	}
	if err = writeRouteFile(path, next); err != nil {
		return err
	}
	logger.Info(`策略路由已从系统配置移除`, zap.String(`path`, path), zap.String(`entry`, entry))
	return nil
}

// readRouteFile 读取持久化文件；目录不存在时返回明确错误（提示非 systemd-networkd 环境）。
func readRouteFile(path string) ([]string, error) {
	dir := filepath.Dir(path)
	if !fileExists(dir) {
		return nil, fmt.Errorf(`系统配置目录 %s 不存在，当前环境可能未使用 systemd-networkd，持久化未生效`, dir)
	}
	// 路径由 routeFilePath 从内部常量（networkdDir + 归一化地址族）拼出，
	// 不含外部输入，无遍历面（G304 例外）。
	data, err := os.ReadFile(path) // #nosec G304 -- 路径由内部常量派生，无外部输入
	if err != nil {
		if os.IsNotExist(err) {
			return []string{routeHeader}, nil
		}
		return nil, err
	}
	raw := strings.TrimSuffix(string(data), "\n")
	if strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return []string{routeHeader}, nil
	}
	return strings.Split(raw, "\n"), nil
}

// writeRouteFile 原子写回（临时文件 + rename）。
//
// 权限 0600 而非 0644：网络配置文件不该给同机其他用户可读的机会
// （panel 自身以 root 运行，读取不受影响）。gosec G306 要求写入权限
// 不高于 0600，这里就按 0600 落盘。
func writeRouteFile(path string, lines []string) error {
	content := strings.Join(lines, "\n")
	if strings.Compare(content, ``) != 0 {
		content += "\n"
	}
	tmp := path + `.gopanel.tmp`
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// containsLine 判断配置中是否已有同一行（幂等写入）。
func containsLine(lines []string, entry string) bool {
	for _, line := range lines {
		if strings.Compare(trimComment(line), entry) == 0 {
			return true
		}
	}
	return false
}

// removeLine 移除匹配行，返回新内容与是否命中。
func removeLine(lines []string, entry string) ([]string, bool) {
	out := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		if !removed && strings.Compare(trimComment(line), entry) == 0 {
			removed = true
			continue
		}
		out = append(out, line)
	}
	return out, removed
}

// insertBeforePolicySection 把静态路由插在策略路由段之前（保持文件分段结构）。
func insertBeforePolicySection(lines []string, entry string) []string {
	idx := indexOfLine(lines, policySection)
	if idx < 0 {
		return append(lines, entry)
	}
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:idx]...)
	out = append(out, entry)
	out = append(out, lines[idx:]...)
	return out
}

// appendPolicyLine 追加策略路由行（段落标记不存在时先补标记）。
func appendPolicyLine(lines []string, entry string) []string {
	if indexOfLine(lines, policySection) < 0 {
		lines = append(lines, ``, policySection)
	}
	return append(lines, entry)
}

// indexOfLine 查找行号（-1 表示不存在）。
func indexOfLine(lines []string, target string) int {
	for i, line := range lines {
		if strings.Compare(strings.TrimSpace(line), target) == 0 {
			return i
		}
	}
	return -1
}
