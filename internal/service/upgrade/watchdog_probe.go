// watchdog_probe.go 看门狗的端口解析与健康探测。
//
// 全部尽力而为：任何解析 / 探测失败都回退默认值或继续等待，
// 看门狗宁可多等一个窗口，也不因环境异常误回滚到旧版本。
package upgrade

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

const (
	// envServerPort / envConfigPath 与主程序口径一致的环境变量
	// （主程序在 run 前把 CLI -p 注入 GOPANEL_SERVER_PORT，子进程原样继承）
	envServerPort = `GOPANEL_SERVER_PORT`
	envConfigPath = `GOPANEL_CONFIG`
	// watchFallbackPort 端口解析彻底失败时的兜底（与主程序内置默认一致）
	watchFallbackPort = 12395
	// watchDefaultConfigPath 配置文件默认路径（与主程序 resolveConfigFile 一致）
	watchDefaultConfigPath = `/etc/gopanel/config.toml`
)

// probeHealthy 探测面板是否恢复服务：本机回环 HTTP(S) 收到任意响应即视为健康
// （登录页 / 重定向 / 401 都算——只要 HTTP 栈活着，面板就在正常工作）。
// 先试 http 再试 https（自签名证书跳过校验）：面板可能运行在任一协议上。
func probeHealthy(port int) bool {
	if resp, err := probeClient(false).Get(fmt.Sprintf(`http://127.0.0.1:%d/`, port)); err == nil {
		_ = resp.Body.Close()
		return true
	}
	if resp, err := probeClient(true).Get(fmt.Sprintf(`https://127.0.0.1:%d/`, port)); err == nil {
		_ = resp.Body.Close()
		return true
	}
	return false
}

// probeClient 构造单次探测用的客户端（2s 超时；HTTPS 跳过证书校验）。
func probeClient(tlsMode bool) *http.Client {
	if !tlsMode {
		return &http.Client{Timeout: watchProbeTimeout}
	}
	return &http.Client{
		Timeout: watchProbeTimeout,
		Transport: &http.Transport{
			// #nosec G402 -- 仅探测本机自签名证书，拿到任何响应即视为健康
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
}

// resolveWatchPort 解析面板监听端口：环境变量 > 配置文件 [server].port > 默认 12395。
// 与主程序取值口径一致（CLI -p 已由父进程注入环境变量并被子进程继承），
// 解析失败不报错：回退默认端口，由健康探测的窗口兜底。
func resolveWatchPort() int {
	if port := parsePort(os.Getenv(envServerPort)); port > 0 {
		return port
	}
	if port := parsePort(readServerPortFromConfig(resolveWatchConfigPath())); port > 0 {
		return port
	}
	return watchFallbackPort
}

// resolveWatchConfigPath 配置文件路径：环境变量 > 命令行 -c/--config > 默认路径。
func resolveWatchConfigPath() string {
	if p := strings.TrimSpace(os.Getenv(envConfigPath)); strings.Compare(p, ``) != 0 {
		return p
	}
	if p := scanConfigFlag(os.Args[1:]); strings.Compare(p, ``) != 0 {
		return p
	}
	return watchDefaultConfigPath
}

// scanConfigFlag 从启动参数中提取 -c / --config 的取值（=值 与 空格分隔都支持）。
func scanConfigFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		for _, name := range []string{`-c`, `--config`} {
			if strings.Compare(arg, name) == 0 && i+1 < len(args) {
				return strings.TrimSpace(args[i+1])
			}
			if strings.HasPrefix(arg, name+`=`) {
				return strings.TrimSpace(arg[len(name)+1:])
			}
		}
	}
	return ``
}

// readServerPortFromConfig 读取配置文件 [server] 段的 port 值；只做行级解析。
// 文件缺失 / 不可读是常态（新版本可能改变配置格式），返回空串回退默认端口，
// 不能成为看门狗退出的理由。
func readServerPortFromConfig(path string) string {
	if strings.Compare(path, ``) == 0 {
		return ``
	}
	data, err := os.ReadFile(path) // #nosec G304 -- 路径来自本机环境变量 / 启动参数，与服务安装口径一致
	if err != nil {
		return ``
	}
	section := ``
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, `[`) && strings.HasSuffix(trimmed, `]`) {
			section = strings.Trim(trimmed, `[]`)
			continue
		}
		if strings.Compare(section, `server`) != 0 {
			continue
		}
		key, value, ok := strings.Cut(trimmed, `=`)
		if !ok || strings.TrimSpace(key) != `port` {
			continue
		}
		return trimInlineComment(value)
	}
	return ``
}

// trimInlineComment 去掉 TOML 行内注释与包裹引号（port = 12395  # 监听端口）。
func trimInlineComment(value string) string {
	value = strings.TrimSpace(value)
	if idx := strings.Index(value, `#`); idx >= 0 {
		value = strings.TrimSpace(value[:idx])
	}
	return strings.Trim(value, `"`)
}

// parsePort 解析端口字符串；合法范围 1-65535，否则返回 0。
func parsePort(raw string) int {
	v := strings.TrimSpace(raw)
	if strings.Compare(v, ``) == 0 {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 65535 {
		return 0
	}
	return n
}
