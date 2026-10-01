// export_types.go 导出相关的类型、错误与工具函数。
package docker

import (
	"errors"
	"os"
	"strings"
	"time"
)

// ErrNoContainers 无可导出容器（引擎返回空列表）。
var ErrNoContainers = errors.New(`没有可导出的容器`)

// ExportSource 导出内容来源：原始编排文件 or 逐容器反推。
type ExportSource string

const (
	// SourceCompose 容器由 compose 编排创建，导出的是原始编排文件原文。
	SourceCompose ExportSource = `compose`
	// SourceDerived 由 docker inspect 逐容器反推生成的 compose。
	SourceDerived ExportSource = `derived`
)

// FullExportResult 全量导出结果（ZIP 字节 + 统计信息）。
type FullExportResult struct {
	Content     []byte               // 导出 ZIP 的字节内容
	Count       int                  // 成功导出的容器数
	Files       []string             // 包内文件路径列表
	Skipped     []string             // 跳过的容器（原因附后）
	Warnings    []string             // 整体告警
	Projects    []ComposeProjectStat // 各编排项目统计
	GeneratedAt time.Time            // 导出生成时间
}

// containerName 取容器名（优先第一名，缺失时回退短 ID）。
func containerName(names []string, id string) string {
	for _, n := range names {
		if trimmed := strings.TrimPrefix(n, `/`); trimmed != `` {
			return trimmed
		}
	}
	return shortID(id)
}

// shortID 截断容器 ID 为前 12 位（与 docker CLI 展示一致）。
func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// sanitizeServiceKey 把容器名转为 compose 服务键（仅保留字母数字与 -_）。
func sanitizeServiceKey(name string) string {
	var sb strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteRune('-')
		}
	}
	key := strings.Trim(sb.String(), `-`)
	if key == `` {
		return `container`
	}
	return key
}

// readSelfHostname 读取当前容器 hostname（用于识别面板自身容器）。
func readSelfHostname() (string, error) {
	data, err := os.ReadFile(`/etc/hostname`)
	if err != nil {
		return ``, err
	}
	return strings.TrimSpace(string(data)), nil
}
