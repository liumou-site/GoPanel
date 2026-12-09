// dns_apply.go 自定义 DNS 的 resolv.conf 落盘与恢复。
//
// 写入策略（可逆，不依赖外部备份文件）：
//   - 应用：移除既有 GoPanel 自定义块 → 将原 nameserver 行改为
//     `#gopanel-orig-nameserver <原行>` 注释保留 → 追加带标记的自定义块；
//   - 恢复：移除自定义块 → 还原 `#gopanel-orig-nameserver` 注释行；
//   - 原子写回（临时文件 + rename），避免写入中断损坏文件。
//
// 部署形态：二进制宿主机安装，直接读写本机 /etc/resolv.conf。
package settings

import (
	"os"
	"strings"
)

const (
	// blockBegin / blockEnd 自定义 DNS 块标记（识别本功能写入的内容）
	blockBegin = `# GoPanel 自定义 DNS 开始 (gopanel-dns)`
	blockEnd   = `# GoPanel 自定义 DNS 结束 (gopanel-dns)`
	// origPrefix 被注释保留的原 nameserver 行前缀
	origPrefix = `#gopanel-orig-nameserver `
)

// resolvConfPathFn 目标路径解析。测试替换为临时文件，避免改动宿主机 resolv.conf。
var resolvConfPathFn = func() string { return `/etc/resolv.conf` }

// resolvConfPath 返回目标 resolv.conf 路径（本机 /etc/resolv.conf）
func resolvConfPath() string { return resolvConfPathFn() }

// osLstat 符号链接探测（模式为普通文件时直读）。
func osLstat(path string) (os.FileInfo, error) { return os.Lstat(path) }

// osModeSymlink 符号链接文件模式位。
const osModeSymlink = os.ModeSymlink

// applyResolvConf 将自定义 DNS 写入 resolv.conf；enabled=false 时恢复原配置。
func applyResolvConf(path string, enabled bool, servers []string) error {
	if !enabled {
		return revertResolvConf(path)
	}
	lines, _, err := readResolvConf(path)
	if err != nil {
		return err
	}
	// 先清理旧自定义块（重复应用不叠加），原 nameserver 已注释的行保持原样
	lines = removeBlock(lines)
	for i, line := range lines {
		if isActiveNameserver(line) {
			lines[i] = origPrefix + strings.TrimSpace(line)
		}
	}
	lines = append(lines, blockBegin)
	for _, s := range servers {
		lines = append(lines, `nameserver `+s)
	}
	lines = append(lines, blockEnd)
	return writeResolvConf(path, lines)
}

// revertResolvConf 恢复系统默认 DNS：移除自定义块并还原被注释的原 nameserver。
func revertResolvConf(path string) error {
	lines, exists, err := readResolvConf(path)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	lines = removeBlock(lines)
	for i, line := range lines {
		if strings.HasPrefix(line, origPrefix) {
			lines[i] = strings.TrimPrefix(line, origPrefix)
		}
	}
	// 内容为空（文件原本不存在或全被清空）时直接删除，还原初始状态
	if isEmpty(lines) {
		return os.Remove(path)
	}
	return writeResolvConf(path, lines)
}

// readResolvConf 读取文件行；文件不存在时返回 exists=false。
func readResolvConf(path string) ([]string, bool, error) {
	// #nosec G304 -- 路径为系统 DNS 配置固定路径（/etc/resolv.conf）
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	raw := strings.TrimSuffix(string(data), "\n")
	if strings.Compare(raw, ``) == 0 {
		return []string{}, true, nil
	}
	return strings.Split(raw, "\n"), true, nil
}

// removeBlock 移除 GoPanel 自定义块（含块标记行）。
// 标记不完整（有开始标记无结束标记，如被用户手动编辑）时保持原样，不破坏文件。
func removeBlock(lines []string) []string {
	out := make([]string, 0, len(lines))
	inBlock := false
	seenEnd := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.Compare(trimmed, blockEnd) == 0:
			if inBlock {
				inBlock = false
				seenEnd = true
			}
		case strings.Compare(trimmed, blockBegin) == 0:
			inBlock = true
		case !inBlock:
			out = append(out, line)
		}
	}
	if seenEnd {
		return out
	}
	return lines
}

// isActiveNameserver 判断是否为生效中的 nameserver 行（非注释）。
func isActiveNameserver(line string) bool {
	trimmed := strings.TrimSpace(line)
	if strings.Compare(trimmed, ``) == 0 || strings.HasPrefix(trimmed, `#`) {
		return false
	}
	return strings.HasPrefix(trimmed, `nameserver`)
}

// nameserverValue 提取 nameserver 行中的地址值。
func nameserverValue(line string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), `nameserver`))
}

// activeNameservers 返回当前文件中生效的 nameserver 地址（含自定义块）。
func activeNameservers(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if isActiveNameserver(line) {
			out = append(out, nameserverValue(line))
		}
	}
	return out
}

// currentNameservers 读取文件并返回生效的 nameserver 地址。
func currentNameservers(path string) []string {
	lines, exists, err := readResolvConf(path)
	if err != nil || !exists {
		return []string{}
	}
	return activeNameservers(lines)
}

// resolvConfApplied 判断当前文件的自定义块是否与配置一致（启用且完全匹配）。
func resolvConfApplied(path string, servers []string) bool {
	lines, exists, err := readResolvConf(path)
	if err != nil || !exists || len(servers) == 0 {
		return false
	}
	block, ok := extractBlock(lines)
	if !ok || len(block) != len(servers) {
		return false
	}
	for i := range servers {
		if strings.Compare(block[i], servers[i]) != 0 {
			return false
		}
	}
	return true
}

// extractBlock 提取自定义块内的 nameserver 地址；标记不完整（有开始无结束）时 ok=false。
func extractBlock(lines []string) ([]string, bool) {
	var block []string
	inBlock := false
	seenEnd := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.Compare(trimmed, blockEnd) == 0:
			if inBlock {
				inBlock = false
				seenEnd = true
			}
		case strings.Compare(trimmed, blockBegin) == 0:
			inBlock = true
		case inBlock && isActiveNameserver(line):
			block = append(block, nameserverValue(line))
		}
	}
	if !seenEnd {
		return nil, false
	}
	return block, true
}

// writeResolvConf 原子写回：先写临时文件再 rename。
func writeResolvConf(path string, lines []string) error {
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

// isEmpty 判断行列表是否全为空白（用于恢复时决定是否删除文件）。
func isEmpty(lines []string) bool {
	for _, line := range lines {
		if strings.Compare(strings.TrimSpace(line), ``) != 0 {
			return false
		}
	}
	return true
}
