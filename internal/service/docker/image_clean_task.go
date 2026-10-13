// image_clean_task.go 镜像清理的后台任务化：批量删除并汇总释放空间。
//
// 清理大镜像可能耗时数十秒，同步 HTTP 请求会踩到前端超时。改为创建任务中心
// 任务并立即返回任务 ID，前端弹窗与任务中心轮询即可看到逐条删除进度；任务
// 结束时在 Result 里给出「删除 N 个、释放 X」的汇总。
package docker

import (
	"context"
	"fmt"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// imageCleanScope 单次镜像清理任务（串行执行，闭包持有无竞态）。
type imageCleanScope struct {
	svc   *Service
	items []CleanImageItem // 待删镜像（含大小，用于汇总释放空间）
}

// CleanImagesTask 创建镜像清理后台任务并返回任务 ID。
// 请求带 IDs 时按 ID 精确删除；未带 IDs 时按 Mode 重新查询候选后整体清理。
func (s *Service) CleanImagesTask(req ImageCleanRequest) (string, error) {
	items, err := s.resolveCleanImages(req)
	if err != nil {
		return ``, err
	}
	if len(items) == 0 {
		return ``, fmt.Errorf(`没有符合条件的可清理镜像`)
	}
	tc := &imageCleanScope{svc: s, items: items}
	name := fmt.Sprintf(`清理镜像 [%d 个]`, len(items))
	if req.Mode != `` {
		name = fmt.Sprintf(`清理%s镜像 [%d 个]`, cleanModeLabel(req.Mode), len(items))
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeDocker,
		Operate: taskdata.OperateImageClean,
		Name:    name,
	}, tasksvc.Step{Name: `删除镜像`, Fn: tc.stepRemove})
}

// resolveCleanImages 归集待删镜像：IDs 优先命中已有大小，否则按模式查候选。
// 大小来自候选查询（删除后无法再统计），是「释放了多少空间」的汇总依据。
func (s *Service) resolveCleanImages(req ImageCleanRequest) ([]CleanImageItem, error) {
	if len(req.IDs) > 0 {
		wanted := make(map[string]bool, len(req.IDs))
		for _, id := range req.IDs {
			wanted[id] = true
		}
		candidates, err := s.ListCleanImages(ImageCleanUnused)
		if err != nil {
			return nil, err
		}
		items := make([]CleanImageItem, 0, len(req.IDs))
		for i := range candidates {
			c := &candidates[i]
			if wanted[c.ID] {
				items = append(items, *c)
				delete(wanted, c.ID)
			}
		}
		// 候选查询可能遗漏（如仍被容器引用），补齐为大小未知的条目
		for _, id := range req.IDs {
			if wanted[id] {
				items = append(items, CleanImageItem{ID: id})
			}
		}
		return items, nil
	}
	if req.Mode != ImageCleanUntagged && req.Mode != ImageCleanUnused {
		return nil, fmt.Errorf(`mode 参数不合法`)
	}
	return s.ListCleanImages(req.Mode)
}

// stepRemove 逐条删除镜像并累计释放空间，写入任务结果汇总。
func (tc *imageCleanScope) stepRemove(ctx context.Context, r *tasksvc.Runner) error {
	res := CleanResult{}
	var freed int64
	total := len(tc.items)
	for i := range tc.items {
		it := &tc.items[i]
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.Logf(`（%d/%d）删除镜像 %s %s`, i+1, total, shortImageID(it.ID), tagSummary(it.Tags))
		if err := tc.svc.RemoveImage(it.ID); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, it.ID+": "+err.Error())
			r.Logf(`⚠ 删除失败：%s`, err.Error())
			continue
		}
		res.Deleted++
		freed += it.SizeBytes
	}
	for _, e := range res.Errors {
		r.Logf(`失败明细：%s`, e)
	}
	tc.svc.tidyAfterImageClean(ctx, r)
	r.SetResult(`%s`, cleanImageSummary(res, freed))
	if res.Deleted == 0 {
		return fmt.Errorf(`全部 %d 个镜像删除失败`, res.Failed)
	}
	return nil
}

// tidyAfterImageClean 删除完成后顺手做一次悬空镜像清理（删除镜像会留下新的
// 悬空层），失败不影响主流程结果。
func (s *Service) tidyAfterImageClean(ctx context.Context, r *tasksvc.Runner) {
	cli, err := s.Client()
	if err != nil {
		return
	}
	if _, err := cli.ImagePrune(ctx, client.ImagePruneOptions{}); err != nil {
		r.Logf(`⚠ 悬空层清理失败（不影响已删镜像）：%v`, err)
		return
	}
	r.Logf(`已清理删除镜像残留的悬空层`)
}

// cleanImageSummary 任务结果文案：删除数、失败数与释放空间。
func cleanImageSummary(res CleanResult, freed int64) string {
	base := fmt.Sprintf(`清理完成：删除 %d 个镜像，释放 %s`, res.Deleted, formatBytes(freed))
	if res.Failed > 0 {
		base += fmt.Sprintf(`，失败 %d 个`, res.Failed)
	}
	return base
}

// tagSummary 镜像标签摘要（无标签显示 <none>）。
func tagSummary(tags []string) string {
	if len(tags) == 0 {
		return `<none>`
	}
	return tags[0]
}

// cleanModeLabel 清理模式中文名（任务标题用）。
func cleanModeLabel(mode string) string {
	switch mode {
	case ImageCleanUntagged:
		return `未标签`
	case ImageCleanUnused:
		return `未使用`
	}
	return ``
}
