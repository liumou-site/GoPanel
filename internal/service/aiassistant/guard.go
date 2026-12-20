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
	// 以下规则针对「用解释器 / 元命令绕过上面按字面匹配的规则」：正则黑名单本身
	// 不是安全边界，但在直控模式（跳过逐条审批）下必须把明显的绕过通道堵死。
	{regexp.MustCompile(`(?i)\b(sh|bash|zsh|dash|ksh)\s+(-\S+\s+)*-c\b`), `禁止用 shell -c 间接执行命令`},
	{regexp.MustCompile(`(?i)\beval\b`), `禁止使用 eval`},
	{regexp.MustCompile(`(?i)(^|[\s;&|])\.\s+/|(^|[\s;&|])source\s+/`), `禁止加载外部脚本`},
	{regexp.MustCompile(`(?i)\bxargs\b`), `禁止使用 xargs 批量执行`},
	{regexp.MustCompile(`(?i)\bfind\b[^\n|;]*-delete\b`), `禁止用 find -delete 批量删除`},
	{regexp.MustCompile(`(?i)\b(python[0-9.]*|perl|ruby|node|php)\s+-(c|e|r)\b`), `禁止用解释器执行内联代码`},
	{regexp.MustCompile(`(?i)\bcrontab\s+-[er]\b`), `禁止改动计划任务`},
	{regexp.MustCompile(`(?i)\b(userdel|groupdel|passwd)\b`), `禁止改动系统账号`},
	{regexp.MustCompile(`(?i)\bkill\s+(-9\s+)?1\b`), `禁止向 1 号进程发送信号`},
	{regexp.MustCompile(`(?i)\bmv\s+/etc\b|>\s*/etc/(shadow|passwd|sudoers)`), `禁止改动系统配置目录`},
	// 元命令 / 提权 / 解释器包装：正则黑名单不能作为唯一边界，但常见绕过通道必须堵死。
	{regexp.MustCompile(`\$\(|` + "`" + `|\$\{|\$\[(a-z|0-9)+\]`), `禁止命令替换或变量间接执行`},
	{regexp.MustCompile(`(?i)\b(sudo|doas|su|runuser)\b`), `禁止提权执行命令`},
	{regexp.MustCompile(`(?i)\b(busybox|env|nohup|setsid|script|expect|strace|gdb)\b`), `禁止通过包装程序间接执行命令`},
	{regexp.MustCompile(`(?i)\bbase64\s+(-d|--decode|-D)\b`), `禁止解码后执行内容`},
	{regexp.MustCompile(`(?i)\b(curl|wget)\b[^\n|;]*\b(-o|--output|-O)\b[^\n|;]*/(etc|usr|bin|sbin|root|home|var/spool)\b`), `禁止直接下载写入系统目录`},
	{regexp.MustCompile(`(?i)\bchmod\s+[0-7]*[4-7][0-7]{2}\s+/`), `禁止放开根目录或系统路径权限`},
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
