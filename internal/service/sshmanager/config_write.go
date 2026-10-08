package sshmanager

// config_write.go sshd_config 的改写与落盘：
// 原地改写（保留注释与原格式）+ 原子写回 + 备份。
// 从 config.go 抽离以控制单文件行数。

import (
	"fmt"
	"os"
	"strings"
)

// set 原地设置指令值：存在则改写第一条（并注释掉后续重复项），否则追加到文件末尾
func (c *sshdConfig) set(keyword, value string) {
	prefix := keyword
	// 统一按 OpenSSH 惯例的大小写输出
	switch strings.ToLower(keyword) {
	case `permitrootlogin`:
		prefix = `PermitRootLogin`
	case `passwordauthentication`:
		prefix = `PasswordAuthentication`
	case `allowusers`:
		prefix = `AllowUsers`
	case `denyusers`:
		prefix = `DenyUsers`
	case `port`:
		prefix = `Port`
	}
	newLine := prefix + ` ` + value
	done := false
	for i, line := range c.Lines {
		kw, _, ok := parseLine(line)
		if !ok || !strings.EqualFold(kw, keyword) {
			continue
		}
		if !done {
			c.Lines[i] = newLine
			done = true
			continue
		}
		// 重复项注释掉，避免「多值」语义歧义
		c.Lines[i] = `#` + strings.TrimSpace(line) + ` # 由 GoPanel 注释（重复项）`
	}
	if !done {
		c.Lines = append(c.Lines, newLine)
	}
	c.reparse()
}

// remove 移除全部匹配指令（注释掉而非物理删除，保证可回溯）
func (c *sshdConfig) remove(keyword, note string) int {
	count := 0
	for i, line := range c.Lines {
		kw, _, ok := parseLine(line)
		if !ok || !strings.EqualFold(kw, keyword) {
			continue
		}
		c.Lines[i] = `#` + strings.TrimSpace(line) + ` # ` + note
		count++
	}
	if count > 0 {
		c.reparse()
	}
	return count
}

// reparse 改写后重新解析，保证内存视图与文件内容一致
func (c *sshdConfig) reparse() {
	c.direct = nil
	c.include = nil
	c.parse()
}

// render 渲染为最终文件内容
func (c *sshdConfig) render() string {
	body := strings.Join(c.Lines, c.EOL)
	if c.TrailNL {
		body += c.EOL
	}
	return body
}

// save 原子写回：先写临时文件再 rename，避免写入中断导致 sshd 配置损坏
func (c *sshdConfig) save() error {
	tmp := c.Path + `.gopanel.tmp`
	// #nosec G304 -- 临时文件名派生自已校验的 sshd 配置路径（仅追加固定后缀）
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, c.Mode)
	if err != nil {
		return fmt.Errorf(`%w: %v`, ErrPermission, err)
	}
	if _, err := f.WriteString(c.render()); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf(`写入 %s 失败: %w`, c.Path, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf(`同步 %s 失败: %w`, c.Path, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`关闭 %s 失败: %w`, c.Path, err)
	}
	if err := os.Rename(tmp, c.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`替换 %s 失败: %w`, c.Path, err)
	}
	return nil
}

// backup 备份当前配置
func (c *sshdConfig) backup() (string, error) {
	// #nosec G304 -- 路径为受控 sshd 配置路径（服务内解析，非请求参数）
	data, err := os.ReadFile(c.Path)
	if err != nil {
		return ``, err
	}
	target := c.Path + `.gopanel.bak`
	// #nosec G703 -- 备份名派生自已校验的 sshd 配置路径（仅追加固定后缀）
	if err := os.WriteFile(target, data, c.Mode); err != nil {
		return ``, err
	}
	return target, nil
}
