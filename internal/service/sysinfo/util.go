package sysinfo

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// commandTimeout 外部命令超时（ip / df 等轻量只读命令，超时即视为不可用）
const commandTimeout = 3 * time.Second

// readText 读取文本文件（失败返回空字符串，调用方按缺失处理）
func readText(path string) string {
	// #nosec G304 -- 读取对象为 /proc、/sys 只读探测路径，不含用户输入
	data, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	return string(data)
}

// readLines 按行读取文本文件（自动去除行首尾空白与空行）
func readLines(path string) []string {
	// #nosec G304 -- 读取对象为 /proc、/sys 只读探测路径，不含用户输入
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	lines := make([]string, 0, 64)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		lines = append(lines, strings.TrimSpace(scanner.Text()))
	}
	return lines
}

// output 执行只读命令并返回合并输出（失败或超时返回空字符串）
func output(name string, args ...string) string {
	res := gcsexec.Run(int(commandTimeout/time.Second), name, args...)
	if res.Err != nil {
		return ``
	}
	return strings.TrimSpace(res.Output)
}

// commandExists 判断可执行文件是否存在
func commandExists(name string) bool {
	return strings.Compare(gcsexec.LookPath(name), ``) != 0
}

// round2 保留两位小数（避免前端展示过长浮点数）
func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// percent 计算百分比（总量为 0 时返回 0）
func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return round2(float64(used) / float64(total) * 100)
}

// parseUint 解析无符号整数（失败返回 0）
func parseUint(s string) uint64 {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// parseFloat 解析浮点数（失败返回 0）
func parseFloat(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

// keyValue 解析「Key: value」形式的一行（未找到返回空字符串）
func keyValue(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return ``, false
	}
	return strings.TrimSpace(line[len(prefix):]), true
}
