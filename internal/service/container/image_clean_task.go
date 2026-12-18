// image_clean_task.go 镜像清理的后台任务化：批量删除并汇总**实际释放**的空间。
//
// 清理大镜像可能耗时数十秒，同步 HTTP 请求会踩到前端超时。改为创建任务中心
// 任务并立即返回任务 ID，前端弹窗与任务中心轮询即可看到逐条删除进度；任务
// 结束时在 Result 里给出「删除 N 个、释放 X」的汇总。
//
// 释放量口径（ISSUE #140）：镜像是**分层共存**在本地内容库里的，逐个镜像是
// 「谁在用哪些层」的引用集合 —— 一个镜像的层可能同时被另外几个镜像引用，
// 删掉它只回收**只有它引用**的层。所以：
//
//	· 前端候选列表给「独占大小」（applyImageRealSizes），答「删它就回收多少」；
//	· 任务结果给「删除前后内容库占用的差值」，答「这一轮**实际**释放了多少」。
//	  ⚠️ 不在这里逐镜像累加「独占大小」：那忽略了一个镜像被删后**新产生的**
//	     悬空层（删除 tag 留下的层由紧随其后的 ImagePrune 真正清掉），
//	     而批量清理时共享层也只在最后一个镜像被删掉的那一刻才真正回收。
//	  引擎取不到真实值时**不报数字**，明说「无法统计」—— 回退去报镜像累计
//	  大小正是本条要修的错（看起来像释放量，其实不是）。
package container

import (
	"context"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

// imageCleanScope 单次镜像清理任务（串行执行，闭包持有无竞态）。
type imageCleanScope struct {
	svc   *Service
	items []CleanImageItem // 待删镜像（大小仅用于日志展示，不作为释放量）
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
	if strings.Compare(req.Mode, ``) != 0 {
		name = fmt.Sprintf(`清理%s镜像 [%d 个]`, cleanModeLabel(req.Mode), len(items))
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeDocker,
		Operate: taskdata.OperateImageClean,
		Name:    name,
	}, tasksvc.Step{Name: `删除镜像`, Fn: tc.stepRemove})
}

// resolveCleanImages 归集待删镜像：IDs 优先命中候选（含真实占用），
// 否则按模式查候选。候选里的占用取自删除前的统计 —— 删除之后就没法再问了。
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
		// 候选查询可能遗漏（如仍被容器引用），补齐为占用未知的条目
		for _, id := range req.IDs {
			if wanted[id] {
				items = append(items, CleanImageItem{ID: id})
			}
		}
		return items, nil
	}
	if strings.Compare(req.Mode, ImageCleanUntagged) != 0 && strings.Compare(req.Mode, ImageCleanUnused) != 0 {
		return nil, fmt.Errorf(`mode 参数不合法`)
	}
	return s.ListCleanImages(req.Mode)
}

// stepRemove 逐条删除镜像（含删除后的悬空层清理），最后给出这一轮真正释放的空间。
func (tc *imageCleanScope) stepRemove(ctx context.Context, r *tasksvc.Runner) error {
	before, metered := layerSpace()
	res := tc.deleteAll(ctx, r)
	tc.svc.tidyAfterImageClean(ctx, r)
	freed, freedOK := tc.freedSpace(before, metered)
	r.SetResult(`%s`, cleanImageSummary(res, freed, freedOK))
	tc.svc.InvalidateInfo()
	if res.Deleted == 0 {
		return fmt.Errorf(`全部 %d 个镜像删除失败`, res.Failed)
	}
	return nil
}

// deleteAll 逐条删除并累计成功 / 失败数。
func (tc *imageCleanScope) deleteAll(ctx context.Context, r *tasksvc.Runner) CleanResult {
	res := CleanResult{}
	total := len(tc.items)
	for i := range tc.items {
		it := &tc.items[i]
		if ctx.Err() != nil {
			return res
		}
		r.Logf(`（%d/%d）删除镜像 %s %s`, i+1, total, shortImageID(it.ID), tagSummary(it.Tags))
		// 引擎侧动作也进任务记录：清理类任务事后要复盘「到底删了哪些 ID」
		r.Command(`DELETE /images/` + it.ID + `?force=1（删除镜像）`)
		if err := tc.svc.RemoveImage(it.ID); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, it.ID+": "+err.Error())
			r.Logf(`⚠ 删除失败：%s`, err.Error())
			r.SetStepProgress(i+1, total)
			continue
		}
		res.Deleted++
		r.SetStepProgress(i+1, total)
	}
	for _, e := range res.Errors {
		r.Logf(`失败明细：%s`, e)
	}
	return res
}

// freedSpace 清理后的实际释放量：删除前后各扫一次本地内容库取差值。
// 统计不到、或被取消（没扫到后一次）时返回 0 并要求调用方不报数字。
func (tc *imageCleanScope) freedSpace(before int64, metered bool) (int64, bool) {
	if !metered {
		return 0, false
	}
	after, ok := layerSpace()
	if !ok {
		return 0, false
	}
	return spaceFreed(before, after)
}

// tidyAfterImageClean 删除完成后顺手做一次悬空镜像清理（删除镜像会留下新的
// 悬空层），失败不影响主流程结果。
func (s *Service) tidyAfterImageClean(ctx context.Context, r *tasksvc.Runner) {
	cli, err := s.Client()
	if err != nil {
		return
	}
	defer func() { _ = cli.Close() }()
	if _, err := cli.ImagePrune(ctx, client.ImagePruneOptions{}); err != nil {
		r.Logf(`⚠ 悬空层清理失败（不影响已删镜像）：%v`, err)
		return
	}
	r.Logf(`已清理删除镜像残留的悬空层`)
}

// cleanImageSummary 任务结果文案：删除数、失败数与**实际释放**的空间。
// freedOK=false 表示统计不到真实值（引擎不报层尺寸 / 命令不可用），
// 此时如实说明「无法统计」，而不是回退去报镜像累计大小（那不是释放量）。
func cleanImageSummary(res CleanResult, freed int64, freedOK bool) string {
	base := fmt.Sprintf(`清理完成：删除 %d 个镜像`, res.Deleted)
	if freedOK {
		base += fmt.Sprintf(`，释放 %s`, formatBytes(freed))
	} else if res.Deleted > 0 {
		base += `，释放空间无法统计（引擎未上报分层占用）`
	}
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
