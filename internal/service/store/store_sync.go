// store_sync.go 配置初始化：宿主机挂载路径不存在时，从容器内补齐应用自带的默认配置。
//
// 挂载有两个方向，配置文件类挂载最怕走成第一个：宿主机路径存在时挂载会**覆盖**
// 容器里的文件（nginx 的 /etc/nginx/conf.d 被一个空目录盖住，默认站点就没了），
// 而用户又没有别的办法把容器里那份默认配置取出来——某些镜像发现配置缺失直接
// 退出，连容器都起不来。于是「先手工创建配置文件才能安装」成了硬性前置条件，
// 既反直觉，又要求用户预先知道该写什么。
//
// 应用在 [[volumes]] 里声明 `[volumes.sync]` 后，安装时面板把这一步补上：
// 容器创建但未启动（docker compose create，不执行镜像的 ENTRYPOINT），
// 再用 docker compose cp 把容器内的默认配置复制到宿主机挂载点。
// create + cp 都不依赖镜像能正常跑起来，因此「配置缺失即退出」的镜像同样适用；
// 只有宿主机缺失的内容才会被复制，用户已有的文件一个字都不动。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// 配置初始化在安装日志中的前缀
const (
	storeSyncLogPrefix     = `[配置初始化]`
	storeSyncWarningPrefix = `[配置初始化] 警告: `
)

// StoreSyncOperation 一条待执行的配置初始化（安装计划内展示，执行时使用）。
// Dir 是「挂载点 + 源的相对后缀」：源就是挂载点本身时两者相同，源在挂载点之下
// （如挂载 conf.d、同步 conf.d/default.conf）时补上后缀，从而只取需要的那一份，
// 而不是整目录。
type StoreSyncOperation struct {
	Host     string `json:"host"`     // 宿主机挂载点（应用声明的路径，原样展示）
	Dir      string `json:"dir"`      // 宿主机实际目标路径（绝对路径）
	Source   string `json:"source"`   // 容器内源路径（应用声明的 [volumes.sync].from）
	Required bool   `json:"required"` // 同步失败是否中断安装
}

// planStoreSyncs 规划配置初始化：只保留声明了 sync 且宿主机缺失内容的挂载。
// workDir 为应用工作目录（相对路径挂载的基准），overrides 为用户在安装向导中
// 改写的宿主机路径（容器路径 → 用户填写值），确保同步落在用户实际挂载的位置。
func planStoreSyncs(mounts []StoreMount, workDir string, overrides map[string]string) ([]StoreSyncOperation, []string) {
	ops := make([]StoreSyncOperation, 0, len(mounts))
	notes := make([]string, 0)
	for _, mount := range mounts {
		from := strings.TrimSpace(mount.SyncFrom)
		if from == `` {
			continue
		}
		container := strings.TrimSpace(mount.Container)
		host := strings.TrimSpace(overrides[container])
		if host == `` {
			host = strings.TrimSpace(mount.Host)
		}
		if host == `` {
			continue
		}
		dir := storeSyncDir(host, workDir)
		target, ok := storeSyncTarget(dir, container, from)
		if !ok {
			notes = append(notes, fmt.Sprintf(
				`挂载 %s 的配置初始化跳过：容器路径 %s 与源路径 %s 没有包含关系`, host, container, from))
			continue
		}
		if _, err := os.Stat(target); err == nil {
			continue // 宿主机已有内容：用户资产优先，不覆盖
		} else if !os.IsNotExist(err) {
			notes = append(notes, fmt.Sprintf(`挂载 %s 的配置初始化跳过：读取宿主机路径失败（%v）`, target, err))
			continue
		}
		ops = append(ops, StoreSyncOperation{
			Host: host, Dir: target, Source: from, Required: mount.SyncRequired,
		})
	}
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].Dir < ops[j].Dir })
	return ops, notes
}

// storeSyncDir 挂载点的宿主机绝对路径：相对路径基于应用工作目录，绝对路径原样。
func storeSyncDir(host, workDir string) string {
	if filepath.IsAbs(host) {
		return filepath.Clean(host)
	}
	return filepath.Clean(filepath.Join(workDir, host))
}

// storeSyncTarget 由宿主机挂载点与容器路径 / 源路径算出实际目标：
//   - 源就是挂载点（或源在挂载点之下）→ 挂载点 加上 源的相对后缀；
//   - 挂载点在源目录之下（如挂载 nginx.conf、源 conf.d）→ 落到挂载点目录内。
func storeSyncTarget(dir, container, from string) (string, bool) {
	if rel, ok := storeSyncRel(container, from); ok {
		return filepath.Join(dir, filepath.FromSlash(rel)), true
	}
	if rel, ok := storeSyncRel(from, container); ok {
		return filepath.Join(dir, filepath.FromSlash(rel)), true
	}
	return ``, false
}

// storeSyncRel 返回 child 相对 base 的斜杠相对路径（child == base 时空串）。
func storeSyncRel(base, child string) (string, bool) {
	if !pathContains(child, base) {
		return ``, false
	}
	if child == base {
		return ``, true
	}
	return strings.TrimPrefix(child, strings.TrimSuffix(base, `/`)+`/`), true
}

// applyStoreSyncs 执行配置初始化（在容器创建阶段之后、启动之前调用）。
// 单条失败按声明的 require 决定中断或仅告警：默认仅告警，容器仍能按现有配置启动。
// 返回安装日志与告警（两者都为空表示本次无需同步）。
func applyStoreSyncs(workDir string, ops []StoreSyncOperation) (string, []string, error) {
	if len(ops) == 0 {
		return ``, nil, nil
	}
	logs := make([]string, 0, len(ops))
	warnings := make([]string, 0)
	for _, op := range ops {
		out, err := runStoreCompose(storeComposeTimeout, workDir, `cp`, op.Source, op.Dir)
		if err == nil {
			logs = append(logs, fmt.Sprintf(`已从容器 %s 初始化 %s（宿主机原先不存在，本次写入）`, op.Source, op.Host))
			continue
		}
		detail := strings.TrimSpace(out)
		msg := fmt.Sprintf(`从容器 %s 初始化 %s 失败: %v`, op.Source, op.Host, err)
		if detail != `` {
			msg += `（` + firstStoreOutputLine(detail) + `）`
		}
		if op.Required {
			return strings.Join(logs, "\n"), warnings, fmt.Errorf(`%s`, msg)
		}
		warnings = append(warnings, msg+`；宿主机路径保持为空，请在应用目录手工放置配置后重启容器`)
	}
	return strings.Join(logs, "\n"), warnings, nil
}

// firstStoreOutputLine 取命令输出的首条非空行（错误详情用，避免把整段日志塞进一行）
func firstStoreOutputLine(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != `` {
			return line
		}
	}
	return ``
}

// formatStoreSyncLogs 汇总配置初始化的日志与告警（回显到安装计划与任务日志）
func formatStoreSyncLogs(logs []string, warnings []string) string {
	if len(logs) == 0 && len(warnings) == 0 {
		return ``
	}
	lines := make([]string, 0, len(logs)+len(warnings))
	for _, line := range logs {
		lines = append(lines, storeSyncLogPrefix+` `+line)
	}
	for _, line := range warnings {
		lines = append(lines, storeSyncWarningPrefix+line)
	}
	return strings.Join(lines, "\n") + "\n"
}

// storeSyncWorkDirOf 按应用标识解析已安装应用的工作目录（升级 / 重装路径用：
// 安装记录里的 WorkDir 是相对面板工作目录的路径，此处换算为绝对路径）。
func storeSyncWorkDirOf(ident string) string {
	if strings.TrimSpace(ident) == `` {
		return ``
	}
	record, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err != nil {
		logger.Debug(`未找到应用安装记录，配置初始化按 spec 声明的相对路径回退`,
			zap.String(`ident`, ident), zap.Error(err))
		return ``
	}
	return absStorePath(record.WorkDir)
}
