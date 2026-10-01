// export_util.go 导出的容器分组、ZIP 写入与清单生成辅助。
package docker

import (
	"archive/zip"
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// projectGroupKey 分组键：编排项目按项目名聚合，非编排容器各自独立。
func projectGroupKey(c *container.InspectResponse) string {
	src := containerComposeSource(containerLabels(c))
	if src.FromCompose {
		return `compose:` + src.Project
	}
	return `single:` + containerDisplayName(c)
}

// containerLabels 取容器标签（Config 为空时返回 nil）。
func containerLabels(c *container.InspectResponse) map[string]string {
	if c == nil || c.Config == nil {
		return nil
	}
	return c.Config.Labels
}

// containerDisplayName 容器展示名（优先容器名，回退短 ID）。
func containerDisplayName(c *container.InspectResponse) string {
	if c == nil {
		return ``
	}
	if c.Name != `` {
		return strings.TrimPrefix(c.Name, `/`)
	}
	return shortID(c.ID)
}

// entriesUnder 取出 ZIP 条目列表中指定前缀下的条目（按字典序）。
func entriesUnder(files []string, prefix string) []string {
	out := []string{}
	for _, f := range files {
		if strings.HasPrefix(f, prefix) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// composeExportResult 把 inspect 结果转为导出结果（含文件名与告警）。
func composeExportResult(c *container.InspectResponse) (*ExportResult, error) {
	name := containerDisplayName(c)
	if name == `` {
		name = shortID(c.ID)
	}
	file, warnings := buildCompose(c, sanitizeServiceKey(name))
	content, err := file.Marshal()
	if err != nil {
		return nil, err
	}
	content = append([]byte("# 由 GoPanel 容器管理导出（docker compose 可直接使用）\n"), content...)
	return &ExportResult{
		FileName: name + `-compose.yml`,
		Content:  content,
		Warnings: warnings,
	}, nil
}

// inspectContainer 读取容器详情。
func inspectContainer(ctx context.Context, cli *client.Client, ref string) (*container.InspectResponse, error) {
	res, err := cli.ContainerInspect(ctx, ref, client.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	return &res.Container, nil
}

// selfContainerName 当前面板自身容器名（读取 /etc/hostname 失败时返回空串）。
func (s *Service) selfContainerName() string {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``
	}
	hostname, err := readSelfHostname()
	if err != nil || hostname == `` {
		return ``
	}
	res, err := cli.ContainerInspect(ctx, hostname, client.ContainerInspectOptions{})
	if err != nil {
		return ``
	}
	return strings.TrimPrefix(res.Container.Name, `/`)
}

// writeZipFile 写入一个 zip 条目。
func writeZipFile(zw *zip.Writer, name string, content []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf(`写入压缩包条目失败: %w`, err)
	}
	if _, err := w.Write(content); err != nil {
		return fmt.Errorf(`写入压缩包内容失败: %w`, err)
	}
	return nil
}

// uniqueName 处理同名容器（不同项目可能出现同名容器名），追加序号避免覆盖。
func uniqueName(seen map[string]int, name string) string {
	seen[name]++
	n := seen[name]
	if n == 1 {
		return name
	}
	ext := filepath.Ext(name)
	return fmt.Sprintf(`%s-%d%s`, strings.TrimSuffix(name, ext), n, ext)
}

// stripYAMLName 去掉建议文件名中的扩展名（zip 内统一使用 .yml）。
func stripYAMLName(name string) string {
	if ext := filepath.Ext(name); ext != `` {
		return strings.TrimSuffix(name, ext)
	}
	return name
}

// prefixWarnings 为全量导出的告警补上容器名前缀，便于定位。
func prefixWarnings(name string, warnings []string) []string {
	out := make([]string, 0, len(warnings))
	for _, w := range warnings {
		out = append(out, fmt.Sprintf(`[%s] %s`, name, w))
	}
	return out
}

// manifest 生成全量包内的 README 清单。
func manifest(result *FullExportResult) string {
	var sb strings.Builder
	sb.WriteString("# GoPanel 容器配置导出\n\n")
	sb.WriteString("导出时间：" + result.GeneratedAt.Format(`2006-01-02 15:04:05`) + "\n\n")
	sb.WriteString(fmt.Sprintf("共 %d 个容器。\n\n", result.Count))
	if len(result.Projects) > 0 {
		sb.WriteString("## 编排项目（原始 yml，未改写）\n\n")
		sb.WriteString("以下项目下的容器由 compose 编排创建，已导出**完整原始编排文件**（含项目内全部服务），" +
			"而非逐容器反推；同项目容器只出现一次。\n\n")
		for _, p := range result.Projects {
			sb.WriteString(fmt.Sprintf("- `%s`（%d 个容器）\n", p.Project, p.Count))
		}
		sb.WriteString("\n```bash\ncd compose/<项目名> && docker compose up -d\n```\n\n")
	}
	sb.WriteString("## 独立容器（逐容器反推）\n\n")
	sb.WriteString("```bash\ndocker compose -f <容器名>-compose.yml up -d\n```\n\n")
	sb.WriteString("## 文件清单\n\n")
	files := append([]string{}, result.Files...)
	sort.Strings(files)
	for _, f := range files {
		sb.WriteString("- `" + f + "`\n")
	}
	if len(result.Skipped) > 0 {
		sb.WriteString("\n## 已跳过\n\n")
		for _, s := range result.Skipped {
			sb.WriteString("- " + s + "\n")
		}
	}
	if len(result.Warnings) > 0 {
		sb.WriteString("\n## 需人工确认\n\n")
		for _, w := range result.Warnings {
			sb.WriteString("- " + w + "\n")
		}
	}
	sb.WriteString("\n> 说明：容器 IP、运行状态等运行时信息不会导出；" +
		"编排项目导出的是磁盘上的原始文件原文，未做合并或改写（多文件编排按 -f 顺序拼接并标注来源）；" +
		"命名卷与绑定挂载保留原名称/路径，跨主机恢复前请确认数据已同步。\n")
	return sb.String()
}
