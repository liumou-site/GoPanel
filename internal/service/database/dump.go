// dump.go 数据库 dump/restore 命令的进程执行（凭据经环境变量传递，不经命令行）。
//
// 安全约定（ISSUE #213）：
//   - 凭据一律通过环境变量（MYSQL_PWD / PGPASSWORD）传入，绝不拼进 argv ——
//     否则 `ps -ef` 可读到密码；
//   - 不再经 `sh -c` 拼接字符串：直接用 exec.Command 传参，天然免去 shell 转义
//     与注入问题；管道由 io.Pipe + gzip.Writer 在进程内实现。
package database

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// gzipCommandOutput 执行命令并把其 stdout 经 gzip 压缩后返回。
// env 追加到当前进程环境（用于传递密码等敏感值）。
func gzipCommandOutput(name string, args, env []string) ([]byte, error) {
	// #nosec G204 -- name/args 由本包按数据库类型固定拼装（见 dumpCommand），非用户直接输入
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if _, ok := err.(*exec.Error); ok {
			return nil, fmt.Errorf(`未找到 %s：请在本机安装数据库客户端工具`, name)
		}
		return nil, err
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, copyErr := io.Copy(gz, stdout)
	gzErr := gz.Close()
	waitErr := cmd.Wait()

	if copyErr != nil {
		return nil, copyErr
	}
	if gzErr != nil {
		return nil, gzErr
	}
	if waitErr != nil {
		if detail := strings.TrimSpace(stderr.String()); strings.Compare(detail, ``) != 0 {
			return nil, fmt.Errorf(`%s 执行失败: %w（%s）`, name, waitErr, trimOutput([]byte(detail)))
		}
		return nil, fmt.Errorf(`%s 执行失败: %w`, name, waitErr)
	}
	return buf.Bytes(), nil
}

// gunzipCommandInput 解压 gzip 文件并把内容喂给命令 stdin（用于恢复）。
// env 追加到当前进程环境（用于传递密码等敏感值）。
func gunzipCommandInput(file, name string, args, env []string) error {
	// #nosec G304 -- 路径为面板数据库备份目录内的转储文件
	raw, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = raw.Close() }()
	gz, err := gzip.NewReader(raw)
	if err != nil {
		return fmt.Errorf(`读取备份文件失败（非 gzip 格式）: %w`, err)
	}
	defer func() { _ = gz.Close() }()

	// #nosec G204 -- name/args 由本包按数据库类型固定拼装（见 restoreCommand），非用户直接输入
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = gz
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf(`%s 执行失败: %w（%s）`, name, err, trimOutput(out))
	}
	return nil
}

// trimOutput 截断命令输出，避免超长日志。
func trimOutput(out []byte) string {
	const maxLen = 500
	s := string(out)
	if len(s) > maxLen {
		return s[:maxLen] + `…`
	}
	return s
}
