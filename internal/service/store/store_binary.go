// store_binary.go 二进制类型商店应用（type = binary）的安装执行与生命周期。
//
// 部署形态与 docker 类型不同：下载 .tar.gz 归档 → 解压到应用工作目录 →
// 定位可执行文件（chmod +x）→ 可选的软链接到 /usr/local/bin → 写入
// systemd 单元 /etc/systemd/system/gopanel-<ident>.service → daemon-reload →
// enable/start。服务由 systemd 管理：电源走 systemctl，日志走 journalctl，
// 运行状态走 systemctl is-active，卸载先 disable --now 再清理文件（见
// store_binary_uninstall.go）。
//
// 安全约定：
//   - 仅接受 .tar.gz 归档（解析期已校验）；解压前先列目录拒绝 ../ 与绝对路径条目；
//   - 可执行文件路径在解析期已限定为安全相对路径（禁 ../），落盘绝对路径只在
//     面板工作目录内拼接；
//   - unit 支持占位符 ${WORKDIR}（解压目录绝对路径）与 ${BINARY}（可执行文件
//     绝对路径），落盘时替换，作者无需预知安装路径。
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 二进制应用 systemd 管理常量
const (
	storeBinaryUnitDir   = `/etc/systemd/system` // 单元文件目录
	storeBinaryUnitPref  = `gopanel-`            // 单元名前缀（避免与其他服务冲突）
	storeBinaryBinLink   = `/usr/local/bin`      // PATH 软链接目录
	storeDownloadTimeout = 600                   // 下载超时（秒）
	storeExtractTimeout  = 300                   // 解压超时（秒）
	storeSystemdTimeout  = 60                    // systemctl / journalctl 超时（秒）
)

// storeUnitNameRe 单元名合法字符：systemd 要求字母数字与 . _ -（不含 /）
var storeUnitNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// safeStoreUnitName 把应用标识换算为安全的 systemd 单元名（含 .service 后缀）。
// 非法字符折叠为 -，结果恒为单级文件名（无 /），杜绝命令注入与路径穿越。
func safeStoreUnitName(ident string) string {
	name := storeUnitNameRe.ReplaceAllString(strings.TrimSpace(ident), `-`)
	name = strings.Trim(name, `.-`)
	// 连续点折叠为单个连字符：单元名保留 . 无意义且 `..` 有路径穿越味道，
	// 统一折叠避免命名歧义（如 a/b..c → a-b-c）
	name = strings.ReplaceAll(name, `..`, `-`)
	if name == `` {
		name = `app`
	}
	return storeBinaryUnitPref + name + `.service`
}

// storeBinaryUnitFile 单元文件落盘绝对路径
func storeBinaryUnitFile(ident string) string {
	return filepath.Join(storeBinaryUnitDir, safeStoreUnitName(ident))
}

// firstNonEmpty 返回第一个非空字符串（命令错误优先用输出诊断，其次用错误原文）
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != `` {
			return v
		}
	}
	return ``
}

// storeSystemctl 执行 systemctl（统一超时与错误封装）
func storeSystemctl(args ...string) (string, error) {
	res := gcsexec.Run(storeSystemdTimeout, `systemctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`systemctl %s 失败: %s`, strings.Join(args, ` `),
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}

// storeSystemctlInTask 在任务里执行 systemctl：完整命令进任务记录、输出进任务日志。
// 二进制应用的安装动作全是「写单元 + systemd 拉起」，事后排障第一句永远是
// 「到底执行了哪条 systemctl」—— 所以这里不再用不回显的 storeSystemctl。
func storeSystemctlInTask(ctx context.Context, r *tasksvc.Runner, args ...string) (string, error) {
	res := r.Exec(ctx, storeSystemdTimeout, `systemctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`systemctl`, args...),
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}

// storeSystemdActive 查询服务运行状态：active / inactive / failed / unknown
func storeSystemdActive(unit string) string {
	res := gcsexec.Run(storeSystemdTimeout, `systemctl`, `is-active`, unit)
	switch strings.TrimSpace(res.Output) {
	case `active`:
		return `running`
	case `inactive`:
		return `stopped`
	case `failed`:
		return `failed`
	default:
		return `unknown`
	}
}

// storeJournalctl 读取服务日志（journalctl -u，--no-pager 防止分页挂起）
func storeJournalctl(unit string, tail int, since string, timestamps bool) (string, error) {
	args := []string{`-u`, unit, `-n`, fmt.Sprintf(`%d`, tail), `--no-pager`}
	if since != `` && since != `all` {
		args = append(args, `--since`, since)
	}
	if timestamps {
		args = append(args, `--timestamps`)
	}
	res := gcsexec.Run(storeSystemdTimeout, `journalctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`journalctl 读取服务日志失败: %s`,
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}

// storeBinaryDownload 下载 .tar.gz 归档到工作目录（优先 curl，回退 wget；
// 均带失败即退出的标志，不落半成品）。URL 在解析期已校验为 .tar.gz。
func storeBinaryDownload(ctx context.Context, r *tasksvc.Runner, workDir, url string) (string, error) {
	archive := filepath.Join(workDir, `archive.tar.gz`)
	if gcsexec.LookPath(`curl`) != `` {
		res := r.Exec(ctx, storeDownloadTimeout, `curl`, `-fsSL`,
			`--connect-timeout`, `30`, `--max-time`, fmt.Sprintf(`%d`, storeDownloadTimeout),
			`-o`, archive, url)
		if res.Err != nil {
			return archive, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`curl`),
				firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
		}
		return archive, nil
	}
	if gcsexec.LookPath(`wget`) != `` {
		res := r.Exec(ctx, storeDownloadTimeout, `wget`, `-q`, `-T`, `30`,
			`-O`, archive, url)
		if res.Err != nil {
			return archive, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`wget`),
				firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
		}
		return archive, nil
	}
	return ``, fmt.Errorf(`宿主环境缺少 curl / wget，无法下载归档`)
}

// storeBinaryArchiveSafe 解压前列出归档条目，拒绝任何含 ../ 或以 / 开头的
// 路径（tar 默认会把 ../ 与绝对路径按字面写入，可能逃逸工作目录）。
func storeBinaryArchiveSafe(ctx context.Context, r *tasksvc.Runner, archive string) error {
	res := r.Exec(ctx, storeExtractTimeout, `tar`, `-tzf`, archive)
	if res.Err != nil {
		return fmt.Errorf(`读取归档目录失败: %s`,
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	for _, line := range strings.Split(res.Output, "\n") {
		entry := strings.TrimSpace(line)
		if entry == `` {
			continue
		}
		clean := strings.TrimPrefix(entry, `./`)
		if strings.HasPrefix(clean, `/`) || strings.Contains(clean, `../`) {
			return fmt.Errorf(`归档包含危险路径条目（%s），已中止解压`, entry)
		}
	}
	return nil
}

// storeBinaryExtract 解压归档到工作目录（先安全校验）
func storeBinaryExtract(ctx context.Context, r *tasksvc.Runner, workDir, archive string) error {
	if err := storeBinaryArchiveSafe(ctx, r, archive); err != nil {
		return err
	}
	res := r.Exec(ctx, storeExtractTimeout, `tar`, `-xzf`, archive, `-C`, workDir)
	if res.Err != nil {
		return fmt.Errorf(`解压失败: %s`,
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return nil
}

// storeBinaryResolve 定位可执行文件：拼接安全相对路径并设置可执行权限。
// 路径已在解析期限定（storeBinaryPathRe），此处只做存在性确认。
func storeBinaryResolve(workDir, binaryPath string) (string, error) {
	abs := filepath.Join(workDir, filepath.FromSlash(binaryPath))
	info, err := os.Stat(abs)
	if err != nil {
		return ``, fmt.Errorf(`解压后未找到声明的二进制文件 %s（%v）`, binaryPath, err)
	}
	if info.IsDir() {
		return ``, fmt.Errorf(`声明的二进制路径 %s 是目录，不是可执行文件`, binaryPath)
	}
	if err := os.Chmod(abs, 0o755); err != nil {
		return ``, fmt.Errorf(`设置可执行权限失败: %v`, err)
	}
	return abs, nil
}

// storeBinaryLink 软链接到 /usr/local/bin（文件名取二进制 basename，已存在
// 时覆盖；目标目录缺失则跳过并提示）。
func storeBinaryLink(binaryAbs string) (string, error) {
	if _, err := os.Stat(storeBinaryBinLink); err != nil {
		return ``, fmt.Errorf(`PATH 目录 %s 不存在，跳过软链接`, storeBinaryBinLink)
	}
	target := filepath.Join(storeBinaryBinLink, filepath.Base(binaryAbs))
	// #nosec G304 -- 目标为固定的 /usr/local/bin 目录 + 本地 basename
	if err := os.Symlink(binaryAbs, target); err != nil {
		if os.IsExist(err) {
			// 已存在同名链接：先移除再重建，保证指向当前版本
			_ = os.Remove(target)
			if err = os.Symlink(binaryAbs, target); err != nil {
				return ``, fmt.Errorf(`软链接到 %s 失败: %v`, target, err)
			}
			return target, nil
		}
		return ``, fmt.Errorf(`软链接到 %s 失败: %v`, target, err)
	}
	return target, nil
}

// storeBinaryResolveArch 把二进制描述里的 ${ARCH} 占位符替换为当前主机架构
// （GOARCH 写法：amd64 / arm64 / arm / 386…，与描述顶层 arch 列表同一口径）。
// 归档地址与包内文件名按架构分发的应用（如 PasswordReset 的 Release 产物
// PasswordReset-server-linux-${ARCH}.tar.gz）在 url / binary_path 里写 ${ARCH}，
// 安装时由面板按主机解析；未使用占位符的应用原样返回。
// 解析只发生在安装计划（dry-run 预览与任务执行共用）里，应用描述原文保持
// 模板不变 —— 同步落库的仍是可复用的原始描述，换一台机器安装各自解析。
func storeBinaryResolveArch(value string) string {
	return strings.ReplaceAll(value, `${ARCH}`, runtime.GOARCH)
}

// storeBinaryRenderUnit 渲染单元配置：替换 ${WORKDIR} 与 ${BINARY} 占位符
// （应用作者无需预知安装路径；未引用占位符时原样落盘）。
func storeBinaryRenderUnit(unit, workDir, binaryAbs string) string {
	replacer := strings.NewReplacer(
		`${WORKDIR}`, workDir,
		`${BINARY}`, binaryAbs,
	)
	rendered := replacer.Replace(unit)
	// 变量文件加载：单元启动前加载工作目录下的 .env（二进制应用的变量统一由
	// 面板落盘与管理）。应用作者已在 unit 里显式声明 EnvironmentFile 时保持
	// 原样，否则自动注入 EnvironmentFile=-<env> —— - 前缀表示变量文件缺失
	// 时不阻断服务启动，避免作者未提供 .env 的模板启动失败。
	if strings.Contains(rendered, `EnvironmentFile=`) {
		return rendered
	}
	envAbs := filepath.ToSlash(filepath.Join(workDir, envfile.FileName))
	lines := strings.Split(rendered, "\n")
	var out []string
	inService := false
	for _, line := range lines {
		out = append(out, line)
		trim := strings.TrimSpace(line)
		if trim == `[Service]` {
			inService = true
			out = append(out, `EnvironmentFile=-`+envAbs)
			continue
		}
		if inService && strings.HasPrefix(trim, `[`) && strings.HasSuffix(trim, `]`) {
			inService = false
		}
	}
	return strings.Join(out, "\n")
}

// storeBinaryWriteUnit 写入单元文件并 daemon-reload
func storeBinaryWriteUnit(ctx context.Context, r *tasksvc.Runner, unitFile, rendered string) error {
	// #nosec G306 -- 单元文件按 systemd 惯例 0644，内容来自应用描述
	if err := os.WriteFile(unitFile, []byte(rendered), 0o644); err != nil {
		return fmt.Errorf(`写入单元文件失败: %v`, err)
	}
	if _, err := storeSystemctlInTask(ctx, r, `daemon-reload`); err != nil {
		return fmt.Errorf(`daemon-reload 失败（单元文件已写入 %s）: %v`, unitFile, err)
	}
	return nil
}

// storeBinaryEnableStart enable + start（AutoStart 时执行；enable 失败不阻断
// start，服务先跑起来最重要，下次开机自动启动项由 enable 决定）
func storeBinaryEnableStart(ctx context.Context, r *tasksvc.Runner, unit string) (string, error) {
	var logs []string
	if out, err := storeSystemctlInTask(ctx, r, `enable`, unit); err != nil {
		logger.Warn(`enable 服务失败`, zap.String(`unit`, unit), zap.String(`output`, truncateStoreOutput(out)), zap.Error(err))
		logs = append(logs, `enable 失败（`+err.Error()+`），仅执行 start`)
	}
	out, err := storeSystemctlInTask(ctx, r, `start`, unit)
	logs = append(logs, strings.TrimSpace(out))
	return strings.Join(logs, "\n"), err
}

// storeBinaryStopDisable 卸载前停服并取消开机自启（disable --now 原子完成）
func storeBinaryStopDisable(unit string) (string, error) {
	return storeSystemctl(`disable`, `--now`, unit)
}
