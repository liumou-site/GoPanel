// ops_file_io.go crontab 文件的低级读写：按行读、原子写、权限属主修正。
// 与 ops_file.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 任务的增删改查编排见 ops_file.go。
package crontab

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
)

// readLines 读取 crontab 文件为行数组
func readLines(path string) []string {
	// #nosec G304 -- 路径为定时任务日志 / spool 文件（面板数据目录内）
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(string(data), "\n")
}

// appendCrontab 追加内容并修正权限属主
func appendCrontab(path, content string) error {
	previous := ``
	// #nosec G304 -- 路径为定时任务日志 / spool 文件（面板数据目录内）
	if data, err := os.ReadFile(path); err == nil {
		previous = string(data)
	}
	if strings.Compare(previous, ``) != 0 && !strings.HasSuffix(previous, "\n") {
		previous += "\n"
	}
	return writeCrontab(path, strings.Split(previous+content, "\n"))
}

// writeCrontab 原子写回 crontab 文件并按来源修正权限与属主
func writeCrontab(path string, lines []string) error {
	content := strings.Join(lines, "\n")
	// 规范结尾：空文件保持为空，否则以换行结尾
	content = strings.TrimRight(content, "\n")
	if strings.Compare(content, ``) != 0 {
		content += "\n"
	}
	tmp := path + `.gopanel-tmp`
	// #nosec G703 -- 临时名派生自面板数据目录路径（仅追加固定后缀）
	if err := os.WriteFile(tmp, []byte(content), spoolFileMode); err != nil {
		return fmt.Errorf(`写入 %s 失败: %w`, path, err)
	}
	defer func() { _ = os.Remove(tmp) }()
	mode := systemFileMode
	if strings.Compare(spoolUserOf(path), ``) != 0 {
		mode = spoolFileMode
		// 用户 crontab 属主修正为该用户
		if owner := spoolUserOf(path); strings.Compare(owner, ``) != 0 {
			if u, err := user.Lookup(owner); err == nil {
				uid, err1 := strconv.Atoi(u.Uid)
				gid, err2 := strconv.Atoi(u.Gid)
				if err1 == nil && err2 == nil {
					_ = os.Chown(tmp, uid, gid)
				}
			}
		}
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf(`替换 %s 失败: %w`, path, err)
	}
	return nil
}

// fileExists 文件是否存在
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && !info.IsDir()
}

// sourceTypeOf 按路径推断来源类型
func sourceTypeOf(path string) string {
	switch {
	case strings.Compare(spoolUserOf(path), ``) != 0:
		return SourceTypeUser
	case strings.Compare(path, `/etc/crontab`) == 0:
		return SourceTypeSystem
	default:
		return SourceTypeCronD
	}
}
