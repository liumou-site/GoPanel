// command_guard.go 会话级命令守卫：提取 → 匹配 → 拦截 → 审计落库。
//
// 挂载点在终端输入泵（pumpWSInput）里：每一帧浏览器输入先过守卫，
// 命中规则时**不写入 SSH 通道**，改向浏览器回写提示与清行序列，
// 再异步落一条拦截审计。未命中则原样放行，并在一行敲完时记录命令。
package bastion

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	cmdrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastioncommand"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// 拦截回写序列：清行（^U）+ 回车，让用户的命令行被吃掉。
const (
	cmdRejectClear = "\x15\r"
	// cmdAuditColumn 审计记录中命令的最大字符数（与模型列宽 1000 对齐）
	cmdAuditColumn = 1000
)

// auditTypes 需要落审计的取证条目类型
const (
	// auditEntered 普通执行（审计留痕，不拦截）
	auditEntered = iota
	// auditBlocked 命中规则被拦截
	auditBlocked
)

// auditEntry 一条待落库的命令审计
type auditEntry struct {
	line    string
	kind    int
	ruleId  uint
	ruleCmd string
}

// CommandGuard 一次会话的命令守卫。
type CommandGuard struct {
	live    *LiveSession    // 运行态对象（取会话号/主机/操作者）
	matcher *CommandMatcher // 禁命令表
	buf     *lineBuffer     // 行缓冲
}

// NewCommandGuard 为一次会话创建守卫（规则来自缓存，变更后下一次会话生效）。
func NewCommandGuard(live *LiveSession) *CommandGuard {
	return &CommandGuard{live: live, matcher: loadMatcher(), buf: newLineBuffer()}
}

// Reject 喂入一帧浏览器输入，返回被拦截的命令行（未拦截返回空串）。
//
// 调用方据返回值决定：非空 → 本帧不写入 SSH 通道，改回写拦截提示；
// 空串 → 原样放行。普通命令在行定界时异步落审计（不拦截）。
func (g *CommandGuard) Reject(data []byte) string {
	if g == nil || g.live == nil {
		return ``
	}
	// 全屏程序（vim/less/top）里按键不是命令，原样放行且不审计
	if g.live.FullScreen() {
		g.buf.Reset()
		return ``
	}
	var rejected string
	g.buf.Feed(data)
	for _, line := range g.buf.Flush() {
		hit := g.matcher.Match(line)
		if hit != nil {
			g.record(auditEntry{line: line, kind: auditBlocked, ruleId: hit.RuleId(), ruleCmd: hit.RuleCmd()})
			if strings.Compare(rejected, ``) == 0 {
				rejected = line
			}
			continue
		}
		g.record(auditEntry{line: line, kind: auditEntered})
	}
	return rejected
}

// record 异步落一条审计（审计失败只记日志，不影响会话）。
func (g *CommandGuard) record(e auditEntry) {
	m := g.hitModel(e)
	if m == nil {
		return
	}
	writeHitAsync(m)
}

// auditQueue 审计落库队列（容量足够吸收一次批量粘贴产生的命令）。
var auditQueue = make(chan *bastiondata.CommandHit, 256)

// auditInFlight 统计已入队但尚未写完的审计记录。
// 测试用 drainAudit 等它归零，确保落库协程不会与用例清理（关库 / 删临时
// 目录）赛跑；生产路径只增不等，无额外开销。
var auditInFlight sync.WaitGroup

// init 起唯一的审计写入协程。
//
// 为什么单协程 + 队列，而不是每条命令起一个 goroutine：命令审计是高频路径，
// 每命令一个协程会让 goroutine 数量随敲键速度抖动；队列满则**丢弃该条**并
// 记一条 warn —— 宁可少一条审计，也不让写库反压到终端回显。
func init() { go auditWorker() }

// auditWorker 串行把队列里的记录写进库。
func auditWorker() {
	for m := range auditQueue {
		func() {
			defer auditInFlight.Done()
			if err := cmdrepo.New().CreateHit(m); err != nil {
				logger.Warn(`写入堡垒机命令审计失败`,
					zap.String(`session_id`, m.SessionId), zap.Error(err))
			}
		}()
	}
}

// writeHitAsync 把记录投进队列（满则丢弃并告警）。
func writeHitAsync(m *bastiondata.CommandHit) {
	auditInFlight.Add(1)
	select {
	case auditQueue <- m:
	default:
		auditInFlight.Done()
		logger.Warn(`命令审计队列已满，丢弃一条记录`,
			zap.String(`session_id`, m.SessionId))
	}
}

// hitModel 构造审计记录（超长命令截断，避免撑爆列宽）。
func (g *CommandGuard) hitModel(e auditEntry) *bastiondata.CommandHit {
	if g == nil || g.live == nil {
		return nil
	}
	cmd := truncateRunes(strings.TrimSpace(e.line), cmdAuditColumn)
	if strings.Compare(cmd, ``) == 0 {
		return nil
	}
	return &bastiondata.CommandHit{
		SessionId: g.live.SessionID,
		Username:  g.live.Account,
		HostUuid:  g.live.HostUuid,
		HostName:  g.live.HostName,
		Command:   cmd,
		Blocked:   e.kind == auditBlocked,
		RuleId:    e.ruleId,
		RuleCmd:   e.ruleCmd,
		ClientIp:  g.live.ClientIP,
		Created:   util.ToUint(time.Now().Unix()),
	}
}

// truncateRunes 按字符（非字节）截断，避免截出半个 UTF-8。
func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	out := make([]rune, 0, max)
	for _, r := range s {
		if len(out) >= max {
			break
		}
		out = append(out, r)
	}
	return string(out)
}
