// docker_log.go 容器日志体检：目录占用与 daemon.json 的 log-opts 上限核对。
//
// 从 docker.go 拆出（单文件 ≤300 行门禁）：日志是「容器把盘写满」的第二大
// 来源，两项判定都指向同一个修法——配 log-opts，且都带 Config 动作标记
// （体检页「去配置」直接写 daemon.json）。
package systemcheck

import (
	"fmt"
	"path"
	"strings"
)

// dockerLogItem 容器日志目录整体占用。
//
// 逐文件 du 代价高且收益有限，只测 containers 整体：超过 1 GiB 说明日志已在
// 无限制地涨，这与 daemon.json 缺 log-opts 是同一件事的两个证据。
func dockerLogItem(p *probe, root string) *Item {
	logDir := path.Join(root, `containers`)
	size, err := parseDuBytes(p.Run(`du`, `-sb`, logDir))
	if err != nil || size <= dockerLogWarnBytes {
		return nil
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelWarning,
		Title:    fmt.Sprintf(`Docker 容器日志占用 %s`, humanBytes(size)),
		Detail:   fmt.Sprintf(`%s 已占 %s，容器 json 日志未限大小时会一直涨到分区写满`, logDir, humanBytes(size)),
		Target:   logDir,
		Advice:   `配 daemon.json 的 "log-opts": {"max-size": "100m", "max-file": "3"} 后重建容器；现存大日志可 truncate -s 0 对应 *-json.log 释放空间`,
		Config:   ConfigActionDockerLog,
	}
}

// dockerLogOptItem daemon.json 缺日志上限的提示（broken 为真时不判字段）。
//
// 为什么必须报：镜像层至少看得见增长，而容器 stdout 的 json 日志默认**无上限**，
// 一个话痨容器几天就能写满分区——这是仅次于数据目录的第二大原因。
// 非 json-file / local 驱动自带轮转机制，不配置也不必然失控，故跳过。
func dockerLogOptItem(cfg daemonConfig, broken bool) *Item {
	if broken || strings.Compare(strings.TrimSpace(cfg.LogOpts.MaxSize), ``) != 0 {
		return nil
	}
	if driver := strings.TrimSpace(cfg.LogDriver); strings.Compare(driver, ``) != 0 && strings.Compare(driver, `json-file`) != 0 && strings.Compare(driver, `local`) != 0 {
		return nil
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelInfo,
		Title:    `Docker 容器日志未限制大小`,
		Detail:   `daemon.json 未配置 log-opts.max-size，容器 stdout/stderr 的 json 日志默认无上限，单个容器可长到几十 GB 并写满分区`,
		Target:   dockerDaemonFile,
		Advice:   `在 daemon.json 加 "log-opts": {"max-size": "100m", "max-file": "3"}（仅对新建容器生效，存量容器需重建）`,
		Config:   ConfigActionDockerLog,
	}
}
