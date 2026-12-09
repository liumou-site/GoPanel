package aiassistant

import (
	"regexp"
	"strings"
)

// 危险命令规则表：参考 internal/service/bastion/command_guard.go 的会话守卫思路，
// 但独立实现（AI 建议命令是一次性脚本，命中即拒绝执行，不进入 shell 通道）。
// 这是「纵深防御」的一层，不能替代用户逐条审批。
var dangerRules = []struct {
	pattern *regexp.Regexp
	reason  string
}{
	{regexp.MustCompile(`(?i)\brm\s+(-[a-z]*\s+)*(-[a-z]*[rf][a-z]*\s+)*/(?:\s|$|\*)`), `禁止删除根目录`},
	{regexp.MustCompile(`(?i)\brm\s+-[a-z]*[rf][a-z]*\s+/[a-z]*\*`), `禁止递归删除根目录下全部内容`},
	{regexp.MustCompile(`(?i)\bmkfs(\.|\s)`), `禁止格式化文件系统`},
	{regexp.MustCompile(`(?i)\bdd\s+.*\bof=/dev/(sd|nvme|vd|hd)`), `禁止直接写块设备`},
	{regexp.MustCompile(`(?i)>\s*/dev/(sd|nvme|vd|hd)`), `禁止重定向覆盖块设备`},
	{regexp.MustCompile(`(?i)\b(wipefs|sgdisk|parted)\b.*\b/dev/`), `禁止擦除磁盘分区表`},
	{regexp.MustCompile(`(?i)\b(reboot|shutdown|poweroff|halt|init\s+0|systemctl\s+(reboot|poweroff))\b`), `禁止重启或关闭服务器`},
	{regexp.MustCompile(`(?i)(curl|wget)[^\n|;]*\|\s*(sudo\s+)?(ba)?sh\b`), `禁止管道下载并直接执行`},
	{regexp.MustCompile(`:\(\)\s*\{\s*:\|:&\s*\}\s*;?:`), `禁止 fork 炸弹`},
	{regexp.MustCompile(`(?i)\bchmod\s+-R\s+[0-7]*7{2,}\s+/(\s|$)`), `禁止对根目录递归放开全部权限`},
	{regexp.MustCompile(`(?i)\bchown\s+-R\s+\S+\s+/(\s|$)`), `禁止递归变更根目录属主`},
	{regexp.MustCompile(`(?i)\bmv\s+/(\s|$)|\brm\s+-[a-z]*\s+/etc\b`), `禁止移动或删除系统根目录/配置目录`},
	{regexp.MustCompile(`(?i)\b(tee|cat)\s*>\s*/etc/(shadow|passwd|sudoers)`), `禁止覆盖系统账号配置`},
	{regexp.MustCompile(`(?i)\b(iptables|nft)\s+(-F|--flush|flush\s+ruleset)`), `禁止一键清空防火墙规则`},
}

// GuardCommand 检查命令是否命中危险规则；返回是否拦截与原因。
func GuardCommand(cmd string) (bool, string) {
	normalized := strings.TrimSpace(cmd)
	if strings.Compare(normalized, ``) == 0 {
		return true, `命令不能为空`
	}
	if len(normalized) > maxCommandLen {
		return true, `命令过长，已拒绝执行`
	}
	for _, rule := range dangerRules {
		if rule.pattern.MatchString(normalized) {
			return true, rule.reason
		}
	}
	return false, ``
}
