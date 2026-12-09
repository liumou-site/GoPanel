// command.go 数据库终端快捷命令业务：内置只读预设 + 用户自定义命令 CRUD。
//
// 内置预设按归一化类型合并进列表，不落库、不可编辑/删除；自定义命令
// 经 repository 持久化。命令文本只在点击时由前端注入终端，密码从不参与。
package database

import (
	"fmt"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// quickCommandPreset 内置预设项。
type quickCommandPreset struct {
	Name    string
	Command string
}

// builtinQuickCommands 各类型的常用命令（仿 1Panel 的 quickCmd 下拉）。
var builtinQuickCommands = map[string][]quickCommandPreset{
	database.TypeMySQL: {
		{`列出数据库`, `SHOW DATABASES;`},
		{`查看进程`, `SHOW PROCESSLIST;`},
		{`查看版本`, `SELECT VERSION();`},
		{`当前连接数与状态`, `SHOW STATUS LIKE 'Threads_connected';`},
	},
	database.TypePostgresql: {
		{`列出数据库`, `\l`},
		{`列出当前库表`, `\dt`},
		{`查看版本`, `SELECT version();`},
		{`活跃连接`, `SELECT pid, usename, state, query FROM pg_stat_activity LIMIT 10;`},
	},
	database.TypeRedis: {
		{`服务信息`, `INFO`},
		{`键数量`, `DBSIZE`},
		{`客户端列表`, `CLIENT LIST`},
		{`内存上限`, `CONFIG GET maxmemory`},
	},
	database.TypeMongodb: {
		{`列出数据库`, `show dbs`},
		{`当前库状态`, `db.stats()`},
		{`连接数`, `db.serverStatus().connections`},
		{`集合列表`, `show collections`},
	},
}

// builtinQuickCommandPrefix 内置命令的伪 uuid 前缀（不落库）。
const builtinQuickCommandPrefix = `builtin-`

// isBuiltinQuickCommand 是否为只读内置预设。
func isBuiltinQuickCommand(uuid string) bool {
	return strings.HasPrefix(uuid, builtinQuickCommandPrefix)
}

// normalizeQuickDBType 归一化并校验类型；空串表示「全部」。
func normalizeQuickDBType(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ``:
		return ``, nil
	case database.TypeMySQL, database.TypeMariaDB:
		return database.TypeMySQL, nil
	case database.TypePostgresql:
		return database.TypePostgresql, nil
	case database.TypeRedis, database.TypeValkey:
		return database.TypeRedis, nil
	case database.TypeMongodb:
		return database.TypeMongodb, nil
	default:
		return ``, fmt.Errorf(`%w: 不支持的数据库类型 %s`, ErrInvalidInput, v)
	}
}

// builtinViews 内置预设视图（typeFilter 为空时返回全部类型）。
func builtinViews(typeFilter string) []*database.DBQuickCommandView {
	out := make([]*database.DBQuickCommandView, 0)
	for _, t := range []string{database.TypeMySQL, database.TypePostgresql, database.TypeRedis, database.TypeMongodb} {
		if strings.Compare(typeFilter, ``) != 0 && strings.Compare(typeFilter, t) != 0 {
			continue
		}
		for i, p := range builtinQuickCommands[t] {
			out = append(out, &database.DBQuickCommandView{
				Uuid: fmt.Sprintf(`%s%s-%d`, builtinQuickCommandPrefix, t, i),
				Name: p.Name, Command: p.Command, DBType: t,
				Sort: i, Builtin: true,
			})
		}
	}
	return out
}

// validateQuickCommand 自定义命令字段校验（禁止 NUL，长度与列宽对齐）。
func validateQuickCommand(name, command string) error {
	name, command = strings.TrimSpace(name), strings.TrimSpace(command)
	if strings.Compare(name, ``) == 0 || strings.Compare(command, ``) == 0 {
		return fmt.Errorf(`%w: 名称与命令不能为空`, ErrInvalidInput)
	}
	if len([]rune(name)) > 100 || len(command) > 2000 {
		return fmt.Errorf(`%w: 名称或命令过长`, ErrInvalidInput)
	}
	if strings.ContainsRune(command, '\x00') {
		return fmt.Errorf(`%w: 命令不能包含空字符`, ErrInvalidInput)
	}
	return nil
}

// toQuickCommandView 实体转视图。
func toQuickCommandView(m *database.DBQuickCommand) *database.DBQuickCommandView {
	return &database.DBQuickCommandView{
		Uuid: m.Uuid, Name: m.Name, Command: m.Command, DBType: m.DBType,
		Sort: m.Sort, Builtin: m.Builtin, Created: m.Created,
	}
}

// ListQuickCommands 内置预设 + 自定义命令（按类型过滤）。
func (s *Service) ListQuickCommands(dbType string) ([]*database.DBQuickCommandView, error) {
	t, err := normalizeQuickDBType(dbType)
	if err != nil {
		return nil, err
	}
	out := builtinViews(t)
	rows, err := s.commands.List(t)
	if err != nil {
		return nil, err
	}
	for _, m := range rows {
		out = append(out, toQuickCommandView(m))
	}
	return out, nil
}

// CreateQuickCommand 新增自定义命令。
func (s *Service) CreateQuickCommand(req *database.DBQuickCommandCreate) (*database.DBQuickCommandView, error) {
	if req == nil {
		return nil, ErrInvalidInput
	}
	t, err := normalizeQuickDBType(req.DBType)
	if err != nil {
		return nil, err
	}
	if strings.Compare(t, ``) == 0 {
		return nil, fmt.Errorf(`%w: 请选择数据库类型`, ErrInvalidInput)
	}
	name, command := strings.TrimSpace(req.Name), strings.TrimSpace(req.Command)
	if err := validateQuickCommand(name, command); err != nil {
		return nil, err
	}
	m := &database.DBQuickCommand{Name: name, Command: command, DBType: t, Sort: req.Sort}
	if err := s.commands.Create(m); err != nil {
		return nil, err
	}
	return toQuickCommandView(m), nil
}

// UpdateQuickCommand 修改自定义命令（空字段沿用原值）。
func (s *Service) UpdateQuickCommand(req *database.DBQuickCommandUpdate) (*database.DBQuickCommandView, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.Uuid), ``) == 0 {
		return nil, ErrInvalidInput
	}
	if isBuiltinQuickCommand(req.Uuid) {
		return nil, fmt.Errorf(`%w: 内置预设不可修改`, ErrInvalidInput)
	}
	m, err := s.commands.GetBy(strings.TrimSpace(req.Uuid))
	if err != nil {
		return nil, ErrNotFound
	}
	if name := strings.TrimSpace(req.Name); strings.Compare(name, ``) != 0 {
		m.Name = name
	}
	if command := strings.TrimSpace(req.Command); strings.Compare(command, ``) != 0 {
		m.Command = command
	}
	if strings.Compare(req.DBType, ``) != 0 {
		t, e := normalizeQuickDBType(req.DBType)
		if e != nil || strings.Compare(t, ``) == 0 {
			return nil, fmt.Errorf(`%w: 不支持的数据库类型`, ErrInvalidInput)
		}
		m.DBType = t
	}
	if req.Sort != nil {
		m.Sort = *req.Sort
	}
	if err := validateQuickCommand(m.Name, m.Command); err != nil {
		return nil, err
	}
	if err := s.commands.Update(m); err != nil {
		return nil, err
	}
	return toQuickCommandView(m), nil
}

// DeleteQuickCommand 删除自定义命令。
func (s *Service) DeleteQuickCommand(uuid string) error {
	if strings.Compare(strings.TrimSpace(uuid), ``) == 0 || isBuiltinQuickCommand(uuid) {
		return fmt.Errorf(`%w: 内置预设不可删除`, ErrInvalidInput)
	}
	if _, err := s.commands.GetBy(uuid); err != nil {
		return ErrNotFound
	}
	return s.commands.Delete(uuid)
}
