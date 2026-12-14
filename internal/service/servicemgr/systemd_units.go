// systemd_units.go 宿主机 systemd 原生 .service 单元的发现、详情与生命周期操作。
//
// 与 catalog 驱动的服务管理互补：这里不限制白名单，按 systemd 实际加载 /
// 安装的 unit 动态展示，供「主机管理 → systemd 服务」页面使用。
// 所有 systemctl 参数都来自固定白名单或严格校验过的 unit 名，避免命令注入。
package servicemgr

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

const (
	// systemdActionTimeout 单次启停 / 自启操作超时：数据库等 forking 服务启动较慢。
	systemdActionTimeoutSeconds = 30
	// systemdLogLines 详情页默认拉取的日志行数。
	systemdLogLines = 100
)

// ErrActionFailed systemd 单元操作执行失败（systemctl 非零退出）。
var ErrActionFailed = errors.New(`systemd 单元操作失败`)

// systemdUnitPattern 允许的 unit 名：字母、数字、_ . @ : -，且必须以 .service 或 .timer 结尾。
// 反斜杠转义的 unit（dev-disk-by\x2d...service）不支持操作，列表仍会展示但标记不可操作。
var systemdUnitPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]+\.(service|timer)$`)

// systemdActionPattern 生命周期操作白名单。
var systemdActionPattern = regexp.MustCompile(`^(start|stop|restart|reload|enable|disable)$`)

// SystemdInventory 返回宿主机全部 .service 单元与 .timer 定时任务。
//
// 合并 systemctl list-units（已加载 / 运行态）与 list-unit-files（已安装 /
// 自启态），这样未启动但已安装的 unit 也能出现在列表中并可直接 start。
func (s *Service) SystemdInventory() *servicemgrdata.SystemdInventory {
	env := s.Environment()
	inv := &servicemgrdata.SystemdInventory{
		Systemd: env.Systemd,
		Hint:    env.Hint,
		Units:   []*servicemgrdata.SystemdUnit{},
		Timers:  []*servicemgrdata.SystemdTimer{},
	}
	if !env.Systemd {
		return inv
	}

	loadedOut, loadedErr := s.run(`systemctl`, `list-units`, `--type=service`,
		`--all`, `--no-legend`, `--no-pager`, `--plain`, `--full`)
	filesOut, filesErr := s.run(`systemctl`, `list-unit-files`, `--type=service`,
		`--no-legend`, `--no-pager`, `--plain`)
	var warnings []string
	if loadedErr != nil {
		warnings = append(warnings, `读取已加载服务失败: `+firstNonEmpty(loadedOut, loadedErr.Error()))
	}
	if filesErr != nil {
		warnings = append(warnings, `读取 unit 文件失败: `+firstNonEmpty(filesOut, filesErr.Error()))
	}
	inv.Units = parseSystemdUnits(loadedOut, filesOut)
	inv.Timers = s.systemdTimers(&warnings)
	inv.Warning = strings.Join(warnings, `；`)
	return inv
}

// systemdTimerShowProps timer 单元需要额外读取的调度与触发属性。
var systemdTimerShowProps = `Id,Description,LoadState,ActiveState,SubState,UnitFileState,` +
	`OnCalendar,OnUnitActiveSec,OnBootSec,OnActiveSec,LastTriggerUSec,NextElapseUSecRealtime,Triggers`

// systemdTimers 枚举全部 .timer 定时任务：list-timers 提供触发时间，
// show 补齐调度表达式与自启态；读取失败只记 warning，不阻塞服务列表。
func (s *Service) systemdTimers(warnings *[]string) []*servicemgrdata.SystemdTimer {
	namesOut, err := s.run(`systemctl`, `list-unit-files`, `--type=timer`,
		`--no-legend`, `--no-pager`, `--plain`)
	if err != nil {
		*warnings = append(*warnings, `读取定时任务失败: `+firstNonEmpty(namesOut, err.Error()))
		return []*servicemgrdata.SystemdTimer{}
	}
	timers := make([]*servicemgrdata.SystemdTimer, 0, 8)
	for _, line := range strings.Split(namesOut, "\n") {
		name := strings.Fields(strings.TrimSpace(line))
		if len(name) == 0 || !strings.HasSuffix(name[0], `.timer`) {
			continue
		}
		timer := s.systemdTimerState(name[0])
		if timer != nil {
			timers = append(timers, timer)
		}
	}
	return timers
}

// systemdTimerState 查询单个 timer 的列表态（列表与操作后回填共用）。
func (s *Service) systemdTimerState(name string) *servicemgrdata.SystemdTimer {
	props := s.systemdShowProps(name, systemdTimerShowProps)
	if strings.Compare(props[`LoadState`], `not-found`) == 0 {
		return nil
	}
	t := &servicemgrdata.SystemdTimer{
		Name:          firstNonEmpty(props[`Id`], name),
		Description:   props[`Description`],
		ActiveState:   props[`ActiveState`],
		SubState:      props[`SubState`],
		UnitFileState: props[`UnitFileState`],
		Enabled:       strings.Compare(props[`UnitFileState`], `enabled`) == 0 || strings.Compare(props[`UnitFileState`], `enabled-runtime`) == 0,
		Active:        strings.Compare(props[`ActiveState`], `active`) == 0,
		Schedule:      systemdTimerSchedule(props),
		NextElapse:    props[`NextElapseUSecRealtime`],
		LastTrigger:   props[`LastTriggerUSec`],
	}
	// Triggers 属性列出该 timer 到点触发的单元，取第一个 .service
	for _, unit := range strings.Fields(props[`Triggers`]) {
		if strings.HasSuffix(unit, `.service`) {
			t.TriggersUnit = unit
			break
		}
	}
	t.Actionable = !strings.HasSuffix(t.Name, `@.timer`)
	return t
}

// systemdTimerSchedule 从 show 属性归纳调度说明：优先 OnCalendar
// （日历表达式），其次间隔型（OnUnitActiveSec / OnBootSec / OnActiveSec）。
func systemdTimerSchedule(props map[string]string) string {
	if v := strings.TrimSpace(props[`OnCalendar`]); strings.Compare(v, ``) != 0 {
		return `OnCalendar: ` + v
	}
	for _, key := range []string{`OnUnitActiveSec`, `OnBootSec`, `OnActiveSec`} {
		if v := strings.TrimSpace(props[key]); strings.Compare(v, ``) != 0 {
			return key + `: ` + v
		}
	}
	return ``
}

// SystemdDetail 查询单个 unit 的详细状态、systemctl status 与最近日志。
func (s *Service) SystemdDetail(unit string) (*servicemgrdata.SystemdDetail, error) {
	unit, err := s.requireSystemdUnit(unit)
	if err != nil {
		return nil, err
	}
	props := s.systemdShow(unit)
	if len(props) == 0 || strings.Compare(props[`LoadState`], `not-found`) == 0 {
		return nil, fmt.Errorf(`%w: unit %s`, ErrNotFound, unit)
	}

	statusText, statusErr := s.run(`systemctl`, `status`, unit,
		`--no-pager`, `-l`, `--full`)
	if statusErr != nil && strings.Compare(strings.TrimSpace(statusText), ``) == 0 {
		statusText = `读取 systemctl status 失败: ` + statusErr.Error()
	}
	logs, logErr := s.run(`journalctl`, `-u`, unit, `-n`, strconv.Itoa(systemdLogLines),
		`--no-pager`, `--no-hostname`)
	if logErr != nil && strings.Compare(strings.TrimSpace(logs), ``) == 0 {
		logs = `读取 journalctl 失败: ` + logErr.Error()
	}

	state := systemdUnitFromProps(unit, props)
	detail := &servicemgrdata.SystemdDetail{
		Unit:         state,
		FragmentPath: props[`FragmentPath`],
		DropInPaths:  props[`DropInPaths`],
		ServiceType:  props[`Type`],
		ExecStart:    props[`ExecStart`],
		ActiveSince:  props[`ActiveEnterTimestamp`],
		Result:       props[`Result`],
		StatusText:   statusText,
		Logs:         logs,
	}
	// timer 单元补充调度与触发目标
	if strings.HasSuffix(unit, `.timer`) {
		detail.Schedule = systemdTimerSchedule(props)
		for _, tUnit := range strings.Fields(props[`Triggers`]) {
			if strings.HasSuffix(tUnit, `.service`) {
				detail.TriggersUnit = tUnit
				break
			}
		}
	}
	detail.MainPID = atoiDefault(props[`MainPID`])
	detail.ExecMainStatus = atoiDefault(props[`ExecMainStatus`])
	if state != nil && strings.Compare(state.ActiveState, `active`) != 0 && strings.Compare(props[`InactiveEnterTimestamp`], ``) != 0 {
		detail.ActiveSince = props[`InactiveEnterTimestamp`]
	}
	return detail, nil
}

// SystemdAction 对任意合法 unit 执行 systemctl 操作。
func (s *Service) SystemdAction(unit, action string) (*servicemgrdata.SystemdActionResult, error) {
	unit, err := s.requireSystemdUnit(unit)
	if err != nil {
		return nil, err
	}
	action = strings.TrimSpace(action)
	if !systemdActionPattern.MatchString(action) {
		return nil, fmt.Errorf(`%w: 不支持的操作 %s（仅支持 start/stop/restart/reload/enable/disable）`,
			ErrInvalidInput, action)
	}

	props := s.systemdShow(unit)
	if strings.Compare(props[`LoadState`], `not-found`) == 0 {
		return nil, fmt.Errorf(`%w: unit %s`, ErrNotFound, unit)
	}
	out, runErr := s.runWithTimeout(systemdActionTimeoutSeconds, `systemctl`, action, unit)
	if runErr != nil {
		return nil, fmt.Errorf(`%w: systemctl %s %s 失败: %s`,
			ErrActionFailed, action, unit, firstNonEmpty(out, runErr.Error()))
	}
	return &servicemgrdata.SystemdActionResult{
		Unit:   unit,
		Action: action,
		Output: strings.TrimSpace(out),
		Status: s.systemdUnitState(unit),
	}, nil
}

// requireSystemdUnit 校验 unit 名并确认当前环境具备 systemd。
func (s *Service) requireSystemdUnit(unit string) (string, error) {
	unit = strings.TrimSpace(unit)
	if !systemdUnitPattern.MatchString(unit) || len(unit) > 255 {
		return ``, fmt.Errorf(`%w: unit 名不合法`, ErrInvalidInput)
	}
	if strings.HasSuffix(unit, `@.service`) {
		return ``, fmt.Errorf(`%w: 模板 unit 不能直接操作，请选择具体实例`, ErrInvalidInput)
	}
	if !s.hasSystemd() {
		return ``, ErrNotAvailable
	}
	return unit, nil
}

// systemdShow 读取 unit 的常用属性（一次 systemctl show，避免多次子进程）。
// 属性集同时覆盖 service 与 timer 的展示需要（无关属性对另一类 unit 为空）。
func (s *Service) systemdShow(unit string) map[string]string {
	return s.systemdShowProps(unit, systemdTimerShowProps+`,MainPID,Type,ExecStart,ActiveEnterTimestamp,InactiveEnterTimestamp,Result,ExecMainStatus,FragmentPath,DropInPaths`)
}

// systemdShowProps 按指定属性集读取 unit 属性。
func (s *Service) systemdShowProps(unit, props string) map[string]string {
	out, _ := s.run(`systemctl`, `show`, unit, `--property=`+props)
	return parseSystemdProperties(out)
}

// systemdUnitState 查询单个 unit 的列表态（操作完成后回填）。
func (s *Service) systemdUnitState(unit string) *servicemgrdata.SystemdUnit {
	return systemdUnitFromProps(unit, s.systemdShow(unit))
}

// systemdUnitFromProps 把 systemctl show 属性转换为列表态。
func systemdUnitFromProps(unit string, props map[string]string) *servicemgrdata.SystemdUnit {
	if strings.Compare(props[`LoadState`], `not-found`) == 0 {
		return nil
	}
	name := firstNonEmpty(props[`Id`], unit)
	state := props[`ActiveState`]
	sub := props[`SubState`]
	fileState := props[`UnitFileState`]
	return &servicemgrdata.SystemdUnit{
		Name:          name,
		Description:   props[`Description`],
		LoadState:     props[`LoadState`],
		ActiveState:   state,
		SubState:      sub,
		UnitFileState: fileState,
		Enabled:       strings.Compare(fileState, `enabled`) == 0 || strings.Compare(fileState, `enabled-runtime`) == 0,
		Running:       strings.Compare(state, `active`) == 0 && strings.Compare(sub, `running`) == 0,
		Failed:        strings.Compare(state, `failed`) == 0,
		Actionable:    systemdActionable(name, props[`LoadState`]),
	}
}

// runWithTimeout 执行固定超时命令（systemctl 生命周期操作使用）。
func (s *Service) runWithTimeout(timeoutSeconds int, name string, args ...string) (string, error) {
	res := s.exec(timeoutSeconds, name, args...)
	if res.Err != nil {
		return res.Output, res.Err
	}
	return strings.TrimSpace(res.Output), nil
}
