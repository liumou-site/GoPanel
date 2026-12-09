package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 解析 sshd_config 时的有效值上限（防止异常配置导致内存膨胀）
const maxConfigSize = 4 << 20 // 4MB

// sshdConfig 一份已解析的 sshd 配置（保留原始行，便于「原地改写」而非重写整份文件）
type sshdConfig struct {
	Path    string        // 配置文件绝对路径
	Lines   []string      // 原始行（不含换行符）
	EOL     string        // 原文件换行符（保留 CRLF 场景）
	TrailNL bool          // 原文件是否以换行结尾
	Mode    os.FileMode   // 原文件权限（改写后保持不变）
	direct  []directive   // 顶层指令（后续 Include 展开的指令单独记录）
	include []*sshdConfig // 被 Include 的子配置
}

// directive 一条配置指令
type directive struct {
	Keyword string // 指令名（原样大小写）
	Value   string // 指令值（已去除行内注释与首尾空白）
	Line    int    // 行号（从 1 开始）
}

// loadSSHDConfig 读取并解析 sshd_config
func loadSSHDConfig(path string) (*sshdConfig, error) {
	// #nosec G304 -- 路径为受控 sshd 配置路径（服务内解析，非请求参数）
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigSize {
		return nil, fmt.Errorf(`%s 超过 %d 字节，已跳过解析`, path, maxConfigSize)
	}
	text := string(data)
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	trailNL := strings.HasSuffix(text, "\n")
	lines := strings.Split(text, "\n")
	if trailNL && len(lines) > 0 {
		lines = lines[:len(lines)-1] // Split 会在结尾多出一个空元素
	}
	info, _ := os.Stat(path)
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	cfg := &sshdConfig{Path: path, Lines: lines, EOL: eol, TrailNL: trailNL, Mode: mode}
	cfg.parse()
	return cfg, nil
}

// parse 解析顶层指令，并递归展开 Include（OpenSSH 语义：先匹配的取值生效）
func (c *sshdConfig) parse() {
	var includes []string
	for i, line := range c.Lines {
		kw, val, ok := parseLine(line)
		if !ok {
			continue
		}
		c.direct = append(c.direct, directive{Keyword: kw, Value: val, Line: i + 1})
		if strings.EqualFold(kw, `Include`) {
			includes = append(includes, splitFields(val)...)
		}
	}
	for _, pattern := range includes {
		for _, file := range expandInclude(c.Path, pattern) {
			sub, err := loadSSHDConfig(file)
			if err != nil {
				continue // 子配置文件缺失/不可读时忽略，不影响主配置
			}
			c.include = append(c.include, sub)
		}
	}
}

// parseLine 解析单行配置：返回指令名与值；非指令行返回 false
func parseLine(line string) (keyword, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if strings.Compare(trimmed, ``) == 0 || strings.HasPrefix(trimmed, `#`) {
		return ``, ``, false
	}
	// 指令名与值以空白分隔
	idx := strings.IndexAny(trimmed, " \t")
	if idx < 0 {
		return trimmed, ``, true
	}
	keyword = trimmed[:idx]
	value = stripComment(trimmed[idx+1:])
	return keyword, value, true
}

// stripComment 去除值中的行内注释（# 前有空白或出现在开头时视为注释起点）
func stripComment(v string) string {
	for i := 0; i < len(v); i++ {
		if v[i] != '#' {
			continue
		}
		if i == 0 || v[i-1] == ' ' || v[i-1] == '\t' {
			v = v[:i]
			break
		}
	}
	return strings.TrimSpace(v)
}

// splitFields 按空白切分（过滤空串）
func splitFields(v string) []string {
	return strings.Fields(v)
}

// expandInclude 展开 Include 通配路径为具体文件（相对路径基于 sshd_config 所在目录）
func expandInclude(configPath, pattern string) []string {
	if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(filepath.Dir(configPath), pattern)
	}
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		// Glob 语法不支持时按字面路径处理
		if fi, statErr := os.Stat(pattern); statErr == nil && !fi.IsDir() {
			return []string{pattern}
		}
		return nil
	}
	files := make([]string, 0, len(matches))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && !fi.IsDir() {
			files = append(files, m)
		}
	}
	return files
}

// find 查找首个匹配的指令（主配置优先，其次按 Include 顺序）
func (c *sshdConfig) find(keyword string) *directive {
	for i := range c.direct {
		if strings.EqualFold(c.direct[i].Keyword, keyword) {
			return &c.direct[i]
		}
	}
	for _, sub := range c.include {
		if d := sub.find(keyword); d != nil {
			return d
		}
	}
	return nil
}

// findAll 查找全部匹配的指令
func (c *sshdConfig) findAll(keyword string) []directive {
	var out []directive
	for _, d := range c.direct {
		if strings.EqualFold(d.Keyword, keyword) {
			out = append(out, d)
		}
	}
	for _, sub := range c.include {
		out = append(out, sub.findAll(keyword)...)
	}
	return out
}

// get 取首个匹配指令的值（去引号）
func (c *sshdConfig) get(keyword string) string {
	if d := c.find(keyword); d != nil {
		return unquote(d.Value)
	}
	return ``
}

// unquote 去掉配置值两侧的引号
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"') {
		return v[1 : len(v)-1]
	}
	return v
}

// 改写与落盘相关方法（set/remove/reparse/render/save/backup）见 config_write.go

// firstPort 从配置中解析首个监听端口（默认 22）
func (c *sshdConfig) firstPort() string {
	ports := c.findAll(`Port`)
	for _, p := range ports {
		if v := unquote(p.Value); strings.Compare(v, ``) != 0 {
			if _, err := strconv.Atoi(v); err == nil {
				return v
			}
			// 可能是 "PORT 22" 之类的组合写法，取其中数字
			for _, field := range splitFields(v) {
				if _, err := strconv.Atoi(field); err == nil {
					return field
				}
			}
		}
	}
	return ``
}

// userNames 解析可用系统账号（AllowUsers / DenyUsers 中出现过的用户名）
func (c *sshdConfig) userNames(keyword string) []string { //nolint:unused // 仅供单元测试使用
	var out []string
	seen := map[string]bool{}
	for _, d := range c.findAll(keyword) {
		for _, field := range splitFields(d.Value) {
			user, _, _ := splitUserAt(field)
			if strings.Compare(user, ``) == 0 || seen[user] {
				continue
			}
			seen[user] = true
			out = append(out, user)
		}
	}
	return out
}

// splitUserAt 拆分 `user@host` 形式
func splitUserAt(field string) (user, host, raw string) {
	raw = field
	field = strings.TrimSpace(field)
	if i := strings.Index(field, `@`); i >= 0 {
		return field[:i], field[i+1:], raw
	}
	return field, ``, raw
}
