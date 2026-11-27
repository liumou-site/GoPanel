// export.go 容器配置导出：单容器 compose YAML 与全量 ZIP 打包。
//
// 导出策略（Issue #123）：
//  1. 容器由 compose 编排创建且原始文件可读 → 导出**完整原始 yml**（本项目的全部服务），
//     全量导出时同项目只出包一次，而不是每个容器各一份；
//  2. 其余容器（docker run 创建、编排文件已丢失）→ 逐容器 inspect 反推 compose。
package container

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// zipManifestName 全量包内的清单文件名。
const zipManifestName = `README.md`

// ExportCompose 导出单个容器为 compose YAML。
// ref 可为容器名或容器 ID；容器来自编排时导出完整原始编排文件。
func (s *Service) ExportCompose(ref string) (*ExportResult, error) {
	ctx, cancel := withTimeout(exportTimeout)
	defer cancel()
	cli, err := s.clientForRef(ref)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	inspect, err := inspectContainer(ctx, cli, ref)
	if err != nil {
		return nil, err
	}
	if src, ok := s.exportFromComposeSource(inspect); ok {
		return &ExportResult{
			FileName: src.FileName,
			Content:  src.Content,
			Warnings: src.Warnings,
			Source:   SourceCompose,
		}, nil
	}
	result, err := composeExportResult(inspect)
	if err != nil {
		return nil, err
	}
	result.Source = SourceDerived
	return result, nil
}

// ExportAllCompose 导出全部容器为 ZIP。
//
// 同属一个 compose 项目的容器合并为一个目录（原始 yml + .env），
// 非编排来源的容器仍按「每容器一份 YAML」输出；另附 README.md 清单。
func (s *Service) ExportAllCompose() (*FullExportResult, error) {
	ctx, cancel := withTimeout(exportTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	list, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`导出容器配置失败：查询容器列表出错`, zap.Error(err))
		return nil, err
	}
	if len(list.Items) == 0 {
		return nil, ErrNoContainers
	}
	result := &FullExportResult{GeneratedAt: time.Now()}
	// 先按项目分组：来自同一 compose 项目的容器一起导出原文，避免逐容器重复。
	groups, order := groupContainersByProject(ctx, cli, list.Items, result)
	if len(groups) == 0 {
		return nil, ErrNoContainers
	}
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	names := map[string]int{}
	for _, key := range order {
		items := groups[key]
		if len(items) == 0 {
			continue
		}
		src := s.resolveComposeSource(items[0])
		if covered, ok := writeComposeProjectEntry(zw, src, items, result); ok {
			project := projectDirName(src)
			result.Projects = append(result.Projects, ComposeProjectStat{
				Project: project,
				Files:   entriesUnder(result.Files, `compose/`+sanitizeServiceKey(project)+`/`),
				Count:   len(covered),
			})
			result.Count += len(covered)
			continue
		}
		if src.FromCompose {
			result.Warnings = append(result.Warnings, fmt.Sprintf(
				`[project:%s] 原始编排文件不可读，项目内 %d 个容器已改为逐容器反推`,
				src.Project, len(items)))
		}
		if err := writePerContainerEntries(zw, items, names, result); err != nil {
			return nil, err
		}
	}
	if result.Count == 0 {
		return nil, ErrNoContainers
	}
	if err := writeZipFile(zw, zipManifestName, []byte(manifest(result))); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	result.Content = buf.Bytes()
	logger.Info(`导出全部容器配置完成`,
		zap.Int(`containers`, result.Count), zap.Int(`projects`, len(result.Projects)))
	return result, nil
}

// groupContainersByProject 按 compose 项目分组容器：返回分组表与出现顺序。
// 读取配置失败的容器记入 result.Skipped，不中断整体导出。
func groupContainersByProject(
	ctx context.Context, cli *client.Client,
	items []container.Summary, result *FullExportResult,
) (map[string][]*container.InspectResponse, []string) {
	groups := map[string][]*container.InspectResponse{}
	order := []string{}
	for i := range items {
		item := &items[i]
		name := containerName(item.Names, item.ID)
		inspect, err := inspectContainer(ctx, cli, item.ID)
		if err != nil {
			result.Skipped = append(result.Skipped,
				fmt.Sprintf(`%s（读取配置失败: %v）`, name, err))
			logger.Error(`导出容器配置失败`, zap.String(`container`, name), zap.Error(err))
			continue
		}
		key := projectGroupKey(inspect)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], inspect)
	}
	return groups, order
}

// writePerContainerEntries 逐容器反推 compose 并写入 ZIP（非编排来源的兜底路径）。
func writePerContainerEntries(
	zw *zip.Writer, items []*container.InspectResponse,
	names map[string]int, result *FullExportResult,
) error {
	for _, inspect := range items {
		exported, err := composeExportResult(inspect)
		if err != nil {
			result.Skipped = append(result.Skipped,
				fmt.Sprintf(`%s（生成 compose 失败: %v）`, containerDisplayName(inspect), err))
			continue
		}
		file := uniqueName(names, stripYAMLName(exported.FileName)) + `.yml`
		if err := writeZipFile(zw, file, exported.Content); err != nil {
			return err
		}
		result.Count++
		result.Files = append(result.Files, file)
		result.Warnings = append(result.Warnings,
			prefixWarnings(containerDisplayName(inspect), exported.Warnings)...)
	}
	return nil
}
