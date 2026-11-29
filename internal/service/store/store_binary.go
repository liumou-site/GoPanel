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
//   - 仅接受 .tar.gz 归档（解析期已校验）；解压前先解析 `tar -tzf` 条目名，
//     拒绝 ../ 逃逸、绝对路径与反斜杠变体（判定走 pathguard）；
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
	"sort"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings/store"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// storeBinaryDownload 下载 .tar.gz 归档到工作目录（优先 curl，回退 wget；
// 均带失败即退出的标志，不落半成品）。URL 在解析期已校验为 .tar.gz。
// 面板配置了「代理地址」时通过工具参数注入代理（子进程不受面板进程
// Transport 影响，只能走 curl --proxy / wget 的 -e 变量）。
func storeBinaryDownload(ctx context.Context, r *tasksvc.Runner, workDir, url string) (string, error) {
	cfg := settingssvc.GithubAccelGet()
	if cfg != nil && cfg.Enabled && parseGitHubReleaseTarget(url) != nil {
		return storeBinaryDownloadAccelerated(ctx, accelDownloadParams{
			Runner: r, WorkDir: workDir, RawURL: url, Config: *cfg,
		})
	}
	return storeBinaryDownloadDirect(ctx, r, workDir, url)
}

// storeBinaryDownloadDirect 非 GitHub 源或加速关闭时的原有 curl/wget 直连下载。
func storeBinaryDownloadDirect(ctx context.Context, r *tasksvc.Runner, workDir, url string) (string, error) {
	archive := filepath.Join(workDir, `archive.tar.gz`)
	if gcsexec.LookPath(`curl`) != `` {
		args := append([]string{`curl`, `-fsSL`,
			`--connect-timeout`, `30`, `--max-time`, fmt.Sprintf(`%d`, storeDownloadTimeout)},
			storeProxyArgs(`curl`)...)
		args = append(args, `-o`, archive, url)
		res := r.Exec(ctx, storeDownloadTimeout, args[0], args[1:]...)
		if res.Err != nil {
			return archive, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`curl`),
				firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
		}
		return archive, nil
	}
	if gcsexec.LookPath(`wget`) != `` {
		args := append([]string{`wget`, `-q`, `-T`, `30`}, storeProxyArgs(`wget`)...)
		args = append(args, `-O`, archive, url)
		res := r.Exec(ctx, storeDownloadTimeout, args[0], args[1:]...)
		if res.Err != nil {
			return archive, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`wget`),
				firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
		}
		return archive, nil
	}
	return ``, fmt.Errorf(`宿主环境缺少 curl / wget，无法下载归档`)
}

// storeProxyArgs 按工具返回代理参数（未配置代理或地址非法时返回 nil）。
// curl 支持 http/https/socks5；wget 只认 http/https（-e 注入变量），
// socks5 时保持直连（wget 无 socks 支持）。
func storeProxyArgs(tool string) []string {
	u := httpx.CurrentProxy()
	if u == nil {
		return nil
	}
	if tool == `curl` {
		return []string{`--proxy`, u.String()}
	}
	if u.Scheme == `socks5` {
		return nil
	}
	return []string{`-e`, `use_proxy=yes`, `-e`, `http_proxy=` + u.String(), `-e`, `https_proxy=` + u.String()}
}

// storeBinaryArchiveSafe 解压前逐条校验归档条目：`tar -tzf` 的输出必须真的
// 被解析，否则「预检」只是个退出码。判定交给 pathguard.EntryPath ——
// 绝对路径、`..` 逃逸、反斜杠变体、盘符一律拒绝。
// 目标是应用工作目录（workDir），条目解析不出来即中止解压。
func storeBinaryArchiveSafe(ctx context.Context, r *tasksvc.Runner, workDir, archive string) error {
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
		if _, err := pathguard.EntryPath(workDir, entry); err != nil {
			return fmt.Errorf(`归档包含危险路径条目（%s），已中止解压: %w`, entry, err)
		}
	}
	return nil
}

// storeBinaryExtract 解压归档到工作目录（先安全校验）
func storeBinaryExtract(ctx context.Context, r *tasksvc.Runner, workDir, archive string) error {
	if err := storeBinaryArchiveSafe(ctx, r, workDir, archive); err != nil {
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
	if err := os.Chmod(abs, 0o755); err != nil { // #nosec G302 -- 离线应用二进制必须带可执行位供其运行用户执行，0755 有意为之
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

// storeBinaryResolveVersion 把二进制地址里的版本解析为本次安装版本：占位符
// （${STORE_APP_VERSION} 及历史别名 ${VERSION}）优先整体替换；无占位符但显式
// 选了 tag 时，把写死的描述版本段对齐到 tag（商店描述常落后于上游发布，不改写
// 会 404）。只替换数字核心、保留每处 v 前缀风格，ReplaceAll 覆盖多次出现。
// 与 ${ARCH} 同口径：只在安装计划里解析，应用描述原文保持模板不变。
func storeBinaryResolveVersion(value, specVersion, tagVersion string) string {
	if value == `` {
		return value
	}
	effective := specVersion
	if tagVersion != `` {
		effective = tagVersion
	}
	if strings.Contains(value, `${STORE_APP_VERSION}`) || strings.Contains(value, `${VERSION}`) {
		value = strings.ReplaceAll(value, `${STORE_APP_VERSION}`, effective)
		return strings.ReplaceAll(value, `${VERSION}`, effective)
	}
	// 无占位符：仅显式选中版本形 tag 且与描述不同时改写，避免 latest / dev 等
	// 非版本 tag 拼出 vlatest 畸形地址；未选 tag 时原样返回，行为向后兼容。
	base := strings.TrimPrefix(strings.TrimSpace(tagVersion), `v`)
	specBase := strings.TrimPrefix(specVersion, `v`)
	if !storeBinaryVersionLike(base) || specBase == `` || base == specBase {
		return value
	}
	// 通用版本段改写（其余出现处保留各自前缀风格）
	value = strings.ReplaceAll(value, specBase, base)
	// 发布归档的 download/<tag>/ 段是 Release 的真实 tag，必须逐字用平台 tag
	// （保留 v 前缀）。不能按「URL 原有风格」改写：share-go 描述写死 0.1.7（无 v），
	// 上游后来改用 v0.1.18 发版，按无 v 拼出的 0.1.18 归档在 CNB 根本不存在（404）。
	// 放在通用改写之后：此时下载段已是新核心号，直接换成带前缀的平台 tag 原文。
	return rewriteStoreReleaseDownloadTag(value, base, strings.TrimSpace(tagVersion))
}

// storeReleaseDownloadTagRe 匹配 Release 下载链接里的版本路径段：
// <host>/<owner>/<repo>/-/releases/download/<tag>/<asset>
// （GitHub 的 releases/download/<tag>/ 与 CNB 的 -/releases/download/<tag>/ 都覆盖）。
var storeReleaseDownloadTagRe = regexp.MustCompile(`(/releases/download/)([^/]+)(/)`)

// rewriteStoreReleaseDownloadTag 把下载路径里的版本段换成平台 tag 原文。
// 只有该段的核心号等于目标版本（带 / 不带 v 都认）时才换，避免误伤 latest 等滚动 tag。
func rewriteStoreReleaseDownloadTag(value, base, tagVersion string) string {
	tagVersion = strings.TrimSpace(tagVersion)
	if tagVersion == `` || base == `` {
		return value
	}
	return storeReleaseDownloadTagRe.ReplaceAllStringFunc(value, func(match string) string {
		parts := storeReleaseDownloadTagRe.FindStringSubmatch(match)
		if len(parts) != 4 || strings.TrimPrefix(parts[2], `v`) != base {
			return match
		}
		return parts[1] + tagVersion + parts[3]
	})
}

// storeBinaryVersionLike 报告去前缀后的 tag 是否以数字开头（形似版本号）；
// latest / dev / release-x 等非版本标签不参与硬编码版本段改写，避免拼出 vlatest。
func storeBinaryVersionLike(core string) bool {
	return len(core) > 0 && core[0] >= '0' && core[0] <= '9'
}

// storeBinaryRenderUnit 渲染单元配置：替换 ${WORKDIR}、${BINARY} 与安装变量
// 占位符（应用作者无需预知安装路径；未引用占位符时原样落盘）。
//
// 变量必须在这里替换成字面值：systemd 的 ExecStart 不读取 EnvironmentFile
// 里的变量做命令行展开（${LOG_LEVEL} 会被展开成空串），直接把占位符留给
// systemd 会让 `-log-level ${LOG_LEVEL}` 变成 `-log-level` 而启动失败。
func storeBinaryRenderUnit(unit, workDir, binaryAbs string, vars map[string]string) string {
	pairs := []string{
		`${WORKDIR}`, workDir,
		`${BINARY}`, binaryAbs,
	}
	keys := make([]string, 0, len(vars))
	for key := range vars {
		if key != `WORKDIR` && key != `BINARY` {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		pairs = append(pairs, `${`+key+`}`, vars[key])
	}
	replacer := strings.NewReplacer(pairs...)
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
