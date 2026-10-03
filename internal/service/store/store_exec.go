// store_exec.go 商店应用安装/卸载的原生执行：面板直接调用 docker compose，
// 不再执行应用自带的任何脚本（规范已禁止脚本，见 ParseStoreApp 的拒绝逻辑）。
package service

import (
	"fmt"
	"path/filepath"
	"strings"

	"cnb.cool/liumou.site/GoPanel/internal/service/gcsexec"
)

// storeComposeTimeout 面板原生执行 compose 的默认超时（秒）
const storeComposeTimeout = 600

// storeInstallPlan 应用安装动作预览（展示给前端的原生步骤，不再有脚本）
func storeInstallPlan(spec *StoreAppSpec) []string {
	if spec.Compose == `` {
		return []string{`该应用未提供 compose 模板，安装后需在应用目录手工补充编排文件`}
	}
	return []string{
		`写入 compose.yaml 与 .env（编排保留 ${VAR} 变量占位，实际值写入 .env）`,
		`docker compose -f compose.yaml up -d（勾选「安装后自动启动」时执行；compose 自动读取同目录 .env 完成插值）`,
	}
}

// runStoreCompose 在应用工作目录执行 docker compose 子命令（up / down 等）。
// 与旧脚本执行器不同：面板直接以 docker compose 原生调用，不再经过 shell 解释器，
// 因此不依赖容器内是否安装 bash（alpine 运行时只有 busybox sh 也能正常工作）。
func runStoreCompose(timeout int, workDir string, args ...string) (string, error) {
	if timeout <= 0 {
		timeout = storeComposeTimeout
	}
	composePath := filepath.Join(workDir, `compose.yaml`)
	fullArgs := append([]string{`compose`, `-f`, composePath}, args...)
	res := gcsexec.Run(timeout, `docker`, fullArgs...)
	out := res.Output
	if res.Err != nil {
		if gcsexec.IsTimeout(res) {
			return out, fmt.Errorf(`docker compose 执行超时（%d 秒）`, timeout)
		}
		if gcsexec.IsNotFound(res) {
			return out, fmt.Errorf(`宿主环境缺少 docker compose 命令，无法执行`)
		}
		return out, res.Err
	}
	return out, nil
}

// composeErrWithOutput 把命令输出附加到错误信息（截断，避免撑爆接口响应）
func composeErrWithOutput(err error, out string) error {
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(out)
	if detail == `` {
		return err
	}
	return fmt.Errorf(`%v\n命令输出:\n%s`, err, truncateStoreOutput(detail))
}

// joinStoreLogs 拼接安装/卸载日志段落（自动去掉首尾空白并按段换行分隔）
func joinStoreLogs(parts ...string) string {
	var sb strings.Builder
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == `` {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(part)
	}
	return sb.String()
}

// truncateStoreOutput 限制错误信息中携带的命令输出长度（保留末尾，报错信息通常出现在尾部）。
// 供错误封装与日志记录共用，避免超大输出撑爆日志与接口响应。
func truncateStoreOutput(out string) string {
	const maxLen = 4096
	if len(out) <= maxLen {
		return out
	}
	return `…（输出过长，前略）` + out[len(out)-maxLen:]
}
