// store_exec.go 商店应用安装/卸载的原生执行：面板直接调用 docker compose，
// 不再执行应用自带的任何脚本（规范已禁止脚本，见 ParseStoreApp 的拒绝逻辑）。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// storeComposeTimeout 面板原生执行 compose 的默认超时（秒）
const storeComposeTimeout = 600

// storeImageRemoveTimeout 单镜像 docker rmi 超时（秒）
const storeImageRemoveTimeout = 120

// storeInstallPlan 应用安装动作预览（展示给前端的原生步骤，不再有脚本）。
// 按应用类型分派：docker 走 compose 链路，binary 走下载解压 + systemd 链路。
func storeInstallPlan(spec *StoreAppSpec) []string {
	if strings.Compare(spec.Type, StoreTypeBinary) == 0 {
		return storeBinaryInstallPlan(spec)
	}
	if strings.Compare(spec.Compose, ``) == 0 {
		return []string{`该应用未提供 compose 模板，安装后需在应用目录手工补充编排文件`}
	}
	steps := []string{
		`写入 compose.yaml 与 .env（编排保留 ${VAR} 变量占位，实际值写入 .env）`,
		`docker compose -f compose.yaml up -d（勾选「安装后自动启动」时执行；compose 自动读取同目录 .env 完成插值）`,
	}
	// 声明了自定义网络的应用，把「会接入哪些服务」提前讲清楚：固定 IP 是
	// 安装期才注入编排的，用户在预览里看不到，事后才发现地址与预期不符
	if names := storeNetworkServiceNames(spec.Networks); len(names) > 0 {
		steps = append(steps, `将声明的自定义网络接入服务：`+strings.Join(names, `、`)+
			`（含固定 IP，写入编排 networks 段）`)
	}
	return steps
}

// storeBinaryInstallPlan 二进制应用的安装动作预览（下载 → 解压 → systemd 注册）。
// ${ARCH} 占位符与安装计划同口径按主机架构解析，预览里看到的就是实际会下载的地址。
func storeBinaryInstallPlan(spec *StoreAppSpec) []string {
	if spec.Binary == nil {
		return []string{`该二进制应用缺少 [binary] 描述段，无法安装`}
	}
	steps := []string{
		`下载归档：` + storeBinaryResolveArch(spec.Binary.URL),
		`解压到应用工作目录（仅支持 .tar.gz）`,
		`定位可执行文件：` + storeBinaryResolveArch(spec.Binary.BinaryPath) + `（设置可执行权限）`,
	}
	if spec.Binary.Symlink {
		steps = append(steps, `软链接到 /usr/local/bin（可在命令行直接调用）`)
	}
	steps = append(steps,
		`写入 systemd 单元：/etc/systemd/system/gopanel-`+safeStoreUnitName(spec.Ident)+`.service 并 daemon-reload`,
		`systemctl enable + start（勾选「安装后自动启动」时执行）`,
	)
	return steps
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
	dockerArgs := storeDockerArgs(fullArgs...)
	res := gcsexec.Run(timeout, `docker`, dockerArgs...)
	out := res.Output
	if res.Err != nil {
		command := tasksvc.CommandLine(`docker`, dockerArgs...)
		if gcsexec.IsTimeout(res) {
			return out, composeErrWithOutput(fmt.Errorf(`命令 %s 执行超时（%d 秒）`, command, timeout), out)
		}
		if gcsexec.IsNotFound(res) {
			return out, fmt.Errorf(`宿主环境缺少 docker compose 命令，无法执行`)
		}
		return out, composeErrWithOutput(fmt.Errorf(`命令 %s 执行失败: %w`, command, res.Err), out)
	}
	return out, nil
}

// runStoreComposeInTask 同 runStoreCompose，但在后台任务里执行：
// 完整命令行记进任务记录（任务中心能看到到底跑了什么）、输出逐行进任务日志。
// 安装 / 卸载这类任务的所有 compose 动作都走这里，而不是事后再拼一份「看起来
// 差不多」的命令串 —— 记下来的必须就是跑过的。
func runStoreComposeInTask(ctx context.Context, r *tasksvc.Runner, workDir string, args ...string) (string, error) {
	return runStoreComposeFileInTask(ctx, r, storeComposeFileParams{ComposePath: filepath.Join(workDir, `compose.yaml`)}, args...)
}

// storeComposeFileParams 指定 compose 文件与可选 --env-file。
type storeComposeFileParams struct {
	ComposePath string
	EnvFile     string
}

// runStoreComposeFileInTask 同 runStoreComposeInTask，但支持指定 compose 文件与
// --env-file（更新前在临时目录校验编排镜像清单时使用，避免写入现有应用目录）。
func runStoreComposeFileInTask(ctx context.Context, r *tasksvc.Runner, p storeComposeFileParams, args ...string) (string, error) {
	fullArgs := []string{`compose`, `-f`, p.ComposePath}
	if strings.Compare(p.EnvFile, ``) != 0 {
		fullArgs = append(fullArgs, `--env-file`, p.EnvFile)
	}
	fullArgs = append(fullArgs, args...)
	dockerArgs := storeDockerArgs(fullArgs...)
	res := r.Exec(ctx, storeComposeTimeout, `docker`, dockerArgs...)
	out := res.Output
	if res.Err != nil {
		command := tasksvc.CommandLine(`docker`, dockerArgs...)
		if gcsexec.IsTimeout(res) {
			return out, composeErrWithOutput(fmt.Errorf(`命令 %s 执行超时（%d 秒）`, command, storeComposeTimeout), out)
		}
		if gcsexec.IsNotFound(res) {
			return out, fmt.Errorf(`宿主环境缺少 docker compose 命令，无法执行`)
		}
		return out, composeErrWithOutput(fmt.Errorf(`命令 %s 执行失败: %w`, command, res.Err), out)
	}
	return out, nil
}

// storeComposeImages 读取 compose 声明的镜像清单（config --format json，
// 同目录 .env 插值已由 compose 解析）。镜像为空、含未解析变量占位的条目跳过。
func storeComposeImages(workDir string) ([]string, error) {
	out, err := runStoreCompose(storeComposeTimeout, workDir, `config`, `--format`, `json`)
	if err != nil {
		return nil, err
	}
	return parseStoreComposeImages(out)
}

// storeComposeImagesInTask 同 storeComposeImages，在任务里执行（命令进任务记录）。
func storeComposeImagesInTask(ctx context.Context, r *tasksvc.Runner, workDir string) ([]string, error) {
	out, err := runStoreComposeInTask(ctx, r, workDir, `config`, `--format`, `json`)
	if err != nil {
		return nil, err
	}
	return parseStoreComposeImages(out)
}

// parseStoreComposeImages 从 docker compose config --format json 的输出提取
// 镜像清单并去重（空镜像 / 未解析 ${VAR} 占位跳过）。
//
// ⚠️ 执行器返回合并输出（stdout + stderr）：compose 对未定义变量的插值告警
// （如应用模板声明了 ${ICP_RECORD} 而 .env 未定义）会混在 JSON 前面，直接
// Unmarshal 的现场是 `invalid character 'i' in literal true (expecting 'r')`
// （解析器把 `time=` 的 `t` 当成 `true` 的开头）。先定位 JSON 起点再用
// Decoder 只取第一个 JSON 值，与 docker 侧 composeJSONImages 同一判据。
func parseStoreComposeImages(out string) ([]string, error) {
	var cfg struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		start := strings.IndexByte(out, '{')
		if start < 0 {
			return nil, fmt.Errorf(`config 输出解析失败: %v`, err)
		}
		if err := json.NewDecoder(strings.NewReader(out[start:])).Decode(&cfg); err != nil {
			return nil, fmt.Errorf(`config 输出解析失败: %v`, err)
		}
	}
	images := make([]string, 0, len(cfg.Services))
	seen := map[string]bool{}
	for _, svc := range cfg.Services {
		image := strings.TrimSpace(svc.Image)
		if strings.Compare(image, ``) == 0 || strings.Contains(image, `${`) || seen[image] {
			continue
		}
		seen[image] = true
		images = append(images, image)
	}
	return images, nil
}

// removeStoreImages 删除 compose 声明的镜像（卸载勾选项）：容器已由 down 删除，
// 逐个 docker rmi（不带 -f），仍被其他容器使用的镜像删除失败即自动保留。
// 单镜像失败不阻断整体，返回追加到卸载日志的说明行。
func removeStoreImages(workDir string) string {
	refs, err := storeComposeImages(workDir)
	if err != nil {
		return fmt.Sprintf(`读取 compose 镜像清单失败，跳过镜像删除：%v`, err)
	}
	if len(refs) == 0 {
		return `compose 未声明任何镜像，跳过镜像删除`
	}
	removed, kept := make([]string, 0, len(refs)), make([]string, 0, len(refs))
	for _, ref := range refs {
		res := gcsexec.Run(storeImageRemoveTimeout, `docker`, storeDockerArgs(`rmi`, ref)...)
		if res.Err != nil {
			kept = append(kept, ref)
			continue
		}
		removed = append(removed, ref)
	}
	line := fmt.Sprintf(`镜像已删除 %d/%d 个`, len(removed), len(refs))
	if len(removed) > 0 {
		line += `：` + strings.Join(removed, `、`)
	}
	if len(kept) > 0 {
		line += fmt.Sprintf(`（%s 仍被其他容器使用或删除失败，已保留）`, strings.Join(kept, `、`))
	}
	return line
}

// composeErrWithOutput 把命令输出附加到错误信息（截断，避免撑爆接口响应）。
// 幂等：错误里已带命令输出（如 runStoreCompose 已合并过）时不重复追加。
func composeErrWithOutput(err error, out string) error {
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(out)
	if strings.Compare(detail, ``) == 0 {
		return err
	}
	if strings.Contains(err.Error(), `命令输出:`) {
		return err
	}
	return fmt.Errorf(`%v\n命令输出:\n%s`, err, truncateStoreOutput(detail))
}

// joinStoreLogs 拼接安装/卸载日志段落（自动去掉首尾空白并按段换行分隔）
func joinStoreLogs(parts ...string) string {
	var sb strings.Builder
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.Compare(part, ``) == 0 {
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
