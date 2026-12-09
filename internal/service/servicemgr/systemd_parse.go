// systemd_parse.go systemctl 文本解析与 unit 名辅助判断。
package servicemgr

import (
	"sort"
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// parseSystemdUnits 合并 list-units 与 list-unit-files 的输出。
func parseSystemdUnits(listOut, filesOut string) []*servicemgrdata.SystemdUnit {
	units := make(map[string]*servicemgrdata.SystemdUnit)
	for _, line := range strings.Split(listOut, "\n") {
		fields := systemdFields(line)
		if len(fields) < 4 || !strings.HasSuffix(fields[0], `.service`) {
			continue
		}
		name := fields[0]
		if _, ok := units[name]; ok {
			continue
		}
		units[name] = &servicemgrdata.SystemdUnit{
			Name:        name,
			Description: strings.Join(fields[4:], ` `),
			LoadState:   fields[1],
			ActiveState: fields[2],
			SubState:    fields[3],
			Running:     strings.EqualFold(fields[2], `active`) && strings.EqualFold(fields[3], `running`),
			Failed:      strings.EqualFold(fields[2], `failed`),
			Actionable:  systemdActionable(name, fields[1]),
		}
	}
	for _, line := range strings.Split(filesOut, "\n") {
		fields := systemdFields(line)
		if len(fields) < 2 || !strings.HasSuffix(fields[0], `.service`) {
			continue
		}
		state, ok := units[fields[0]]
		if !ok {
			state = &servicemgrdata.SystemdUnit{
				Name:        fields[0],
				LoadState:   `not-loaded`,
				ActiveState: `inactive`,
				SubState:    `dead`,
				Actionable:  systemdActionable(fields[0], `not-loaded`),
			}
			units[fields[0]] = state
		}
		state.UnitFileState = fields[1]
		state.Enabled = strings.EqualFold(fields[1], `enabled`) || strings.EqualFold(fields[1], `enabled-runtime`)
		if strings.Compare(state.Description, ``) == 0 {
			state.Description = fields[0]
		}
	}

	out := make([]*servicemgrdata.SystemdUnit, 0, len(units))
	for _, state := range units {
		if strings.Compare(state.Description, ``) == 0 {
			state.Description = state.Name
		}
		out = append(out, state)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := systemdStateRank(out[i]), systemdStateRank(out[j])
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// systemdFields 按空白拆分 systemctl 输出行，并清理失败标记 / 空行。
func systemdFields(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimLeft(line, `●*○`)
	line = strings.TrimSpace(line)
	if strings.Compare(line, ``) == 0 {
		return nil
	}
	return strings.Fields(line)
}

// systemdStateRank 列表排序：失败 > 运行中 > 激活中 > 停止 > 未加载。
func systemdStateRank(unit *servicemgrdata.SystemdUnit) int {
	if unit.Failed {
		return 0
	}
	switch unit.ActiveState {
	case `active`:
		return 1
	case `activating`, `reloading`:
		return 2
	case `inactive`:
		return 3
	}
	return 4
}

// systemdActionable 模板 unit / not-found / 含转义字符的 unit 不可操作。
func systemdActionable(name, loadState string) bool {
	return !strings.EqualFold(loadState, `not-found`) &&
		!strings.HasSuffix(name, `@.service`) &&
		systemdUnitPattern.MatchString(name)
}

// parseSystemdProperties 解析 systemctl show 的 Key=Value 输出。
func parseSystemdProperties(out string) map[string]string {
	props := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(line, `=`)
		if ok {
			props[strings.TrimSpace(key)] = value
		}
	}
	return props
}

// atoiDefault 解析整数，失败返回 0。
func atoiDefault(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return n
}
