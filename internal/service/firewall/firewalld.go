package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// firewalldBackend firewalld 实现（RHEL / CentOS / Rocky / Alma / openEuler / Fedora）
//
// 统一采用永久规则（--permanent）+ 运行时同步的策略：
// 规则先写入永久配置，再执行 --reload 生效，避免重启后丢失。
// 若 reload 失败（如 firewalld 未运行），则回退到仅写入运行时。
type firewalldBackend struct {
	runner *Runner // 命令执行器
	cmd    string  // firewall-cmd 可执行文件名
}

const firewalldCmd = `firewall-cmd`

func newFirewalld(runner *Runner) *firewalldBackend {
	return &firewalldBackend{runner: runner, cmd: firewalldCmd}
}

// Kind 实现类型
func (b *firewalldBackend) Kind() Backend { return BackendFirewalld }

// probe 探测 firewalld 状态
func (b *firewalldBackend) probe() *firewalldata.Status {
	if !b.runner.Exists(b.cmd) {
		return nil
	}
	status := &firewalldata.Status{Supported: true}
	if out, err := b.runner.Output(b.cmd, `--version`); err == nil {
		status.Version = out
	}
	state, err := b.runner.Output(b.cmd, `--state`)
	if err != nil || !strings.EqualFold(strings.TrimSpace(state), `running`) {
		status.Message = `firewalld 已安装但未运行`
		return status
	}
	status.Enabled = true
	status.Running = true
	status.Version = b.versionWithState(status.Version)
	return status
}

// versionWithState 拼接 firewalld 版本与默认区域信息
func (b *firewalldBackend) versionWithState(version string) string {
	zone := b.defaultZone()
	if strings.Compare(zone, ``) == 0 {
		return version
	}
	if strings.Compare(version, ``) == 0 {
		return `默认区域: ` + zone
	}
	return fmt.Sprintf(`%s（默认区域: %s）`, version, zone)
}

// defaultZone 读取默认区域
func (b *firewalldBackend) defaultZone() string {
	zone, err := b.runner.Output(b.cmd, `--get-default-zone`)
	if err != nil {
		return ``
	}
	return strings.TrimSpace(zone)
}

// List 查询规则：列出全部区域的永久规则（port / source / rich rule）。
//
// 读取的是「持久化配置」（--permanent）——firewalld 以落盘配置为准，
// 运行时的差异由生效状态列（status.go）比对后标示。
func (b *firewalldBackend) List(q *RuleQuery) ([]*firewalldata.Rule, error) {
	out, err := b.runner.Output(b.cmd, `--permanent`, `--list-all-zones`)
	if err != nil {
		return nil, err
	}
	return filterRules(parseFirewalldZones(out, true), q), nil
}

// Add 新增规则
//
// firewalld 规则一律以 --permanent 写入后 reload，本身没有「仅本次运行」的形态；
// 用户关掉持久化开关时只能按持久规则写入，这里显式告警避免静默忽略。
func (b *firewalldBackend) Add(opt *CreateRuleOption) error {
	zone := opt.Zone
	if strings.Compare(zone, ``) == 0 {
		zone = b.defaultZone()
	}
	if strings.Compare(zone, ``) == 0 {
		zone = `public`
	}
	args, err := b.addArgs(zone, opt)
	if err != nil {
		return err
	}
	if !opt.Persist() {
		logger.Warn(`firewalld 不支持仅本次运行的规则，已按持久规则写入`,
			zap.String(`zone`, zone), zap.String(`port`, opt.Port))
	}
	// 永久规则落盘后 reload 生效；reload 失败时补写运行时规则
	if _, err = b.runner.Output(b.cmd, args...); err != nil {
		return err
	}
	b.reloadOrRuntime(zone, opt)
	return nil
}

// addArgs 组装新增规则命令参数
func (b *firewalldBackend) addArgs(zone string, opt *CreateRuleOption) ([]string, error) {
	base := []string{`--zone`, zone, `--permanent`}
	switch Action(opt.Action) {
	case ActionAllow:
		return b.allowArgs(base, opt)
	case ActionDeny, ActionReject:
		return b.rejectArgs(base, opt)
	default:
		return nil, fmt.Errorf(`不支持的动作: %s`, opt.Action)
	}
}

// allowArgs 放行规则的参数（端口直连或以 rich rule 表达来源限制）
func (b *firewalldBackend) allowArgs(base []string, opt *CreateRuleOption) ([]string, error) {
	if strings.Compare(opt.Port, ``) == 0 && strings.Compare(opt.Source, ``) == 0 {
		return nil, fmt.Errorf(`端口与来源地址至少填写一项`)
	}
	if strings.Compare(opt.Source, ``) == 0 && strings.Compare(opt.Dest, ``) == 0 && strings.Compare(opt.Protocol, ``) != 0 {
		return append(base, `--add-port=`+opt.Port+`/`+opt.Protocol), nil
	}
	rich := buildRichRule(opt, `accept`)
	return append(base, `--add-rich-rule=`+rich), nil
}

// rejectArgs 拒绝规则的参数（统一使用 rich rule 表达）
func (b *firewalldBackend) rejectArgs(base []string, opt *CreateRuleOption) ([]string, error) {
	if strings.Compare(opt.Port, ``) == 0 && strings.Compare(opt.Source, ``) == 0 && strings.Compare(opt.Dest, ``) == 0 {
		return nil, fmt.Errorf(`端口、来源或目标地址至少填写一项`)
	}
	action := `drop`
	if strings.Compare(string(Action(opt.Action)), string(ActionReject)) == 0 {
		action = `reject`
	}
	return append(base, `--add-rich-rule=`+buildRichRule(opt, action)), nil
}

// reloadOrRuntime 永久规则写入后同步到运行时；reload 失败时用运行时参数直接生效
func (b *firewalldBackend) reloadOrRuntime(zone string, opt *CreateRuleOption) {
	if _, err := b.runner.Output(b.cmd, `--reload`); err == nil {
		return
	}
	runtimeArgs, err := b.addArgs(zone, opt)
	if err != nil {
		return
	}
	for i, a := range runtimeArgs {
		if strings.Compare(a, `--permanent`) == 0 {
			runtimeArgs = append(runtimeArgs[:i], runtimeArgs[i+1:]...)
			break
		}
	}
	if result, runErr := b.runner.Run(b.cmd, runtimeArgs...); runErr != nil || result.ExitCode != 0 {
		warnCommand(`firewalld 运行时规则生效失败`, result, runErr)
	}
}

// Remove 删除规则（按 ID 中的原始规则文本精确删除）
