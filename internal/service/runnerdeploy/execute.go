// execute.go 执行 runner-go 下发的免源码镜像部署任务。
package runnerdeploy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

var imageLinePattern = regexp.MustCompile(`(?m)^\s*image:\s*["']?([^\s"']+)["']?\s*$`)

type jobReporter struct {
	client *agentClient
	runID  uint
	seq    int64
}

func (r *jobReporter) log(_ context.Context, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	r.seq++
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = r.client.postEvents(ctx, r.runID, eventsRequest{
		Seq: r.seq,
		Events: []eventItem{{
			At: time.Now(), Kind: `log`, Log: message,
		}},
	})
}

func (s *Service) handleJob(ctx context.Context, info *registerInfo, j *job) {
	jobCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.currentCancel = cancel
	s.status.CurrentRun = fmt.Sprintf(`#%d %s`, j.RunID, strings.TrimSpace(j.DeploymentName))
	s.status.State = `running`
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.currentCancel = nil
		s.status.CurrentRun = ``
		s.status.State = `idle`
		s.status.LastJobAt = time.Now().Unix()
		s.mu.Unlock()
	}()

	started := time.Now()
	reporter := &jobReporter{client: info.client, runID: j.RunID}
	result := &jobResult{}
	status := `success`
	errorText := ``
	switch strings.TrimSpace(j.DeployMode) {
	case `image`:
		if err := s.executeImageDeploy(jobCtx, j, reporter, result); err != nil {
			status, errorText = classifyJobError(err)
			reporter.log(context.Background(), `✖ 部署失败: %s`, errorText)
		}
	case `binary`, `package`:
		if err := s.executeArtifactDeploy(jobCtx, j, reporter, result); err != nil {
			status, errorText = classifyJobError(err)
			reporter.log(context.Background(), `✖ 部署失败: %s`, errorText)
		}
	default:
		status = `failure`
		errorText = `GoPanel 部署端不支持的部署模式: ` + strings.TrimSpace(j.DeployMode)
		reporter.log(jobCtx, `✖ %s`, errorText)
	}
	finished := time.Now()
	completeCtx, completeCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer completeCancel()
	_ = info.client.complete(completeCtx, j.RunID, completeRequest{
		Status: status, Error: errorText, Result: result.summary(),
		SHA: j.SHA, ComposeContent: j.DeployComposeContent,
		ChangedFiles: []string{}, ChangedFilesKnown: false,
		StartedAt: &started, FinishedAt: &finished,
	})
	jobText := fmt.Sprintf(`%s %s`, strings.TrimSpace(j.DeploymentName), status)
	s.setStatus(func(st *settingsdata.RunnerLinkStatus) {
		st.LastJobID = fmt.Sprintf(`#%d`, j.RunID)
		st.LastJobResult = jobText
	})
}

type jobResult struct {
	PulledImages   []string
	UpdatedApps    []string
	ComposeResult  string
	ArtifactResult string
}

func (r *jobResult) summary() string {
	parts := make([]string, 0, 4)
	if len(r.PulledImages) != 0 {
		parts = append(parts, fmt.Sprintf(`拉取镜像 %d 个`, len(r.PulledImages)))
	}
	if len(r.UpdatedApps) != 0 {
		parts = append(parts, fmt.Sprintf(`更新应用 %s`, strings.Join(r.UpdatedApps, `、`)))
	}
	if len(r.ComposeResult) != 0 {
		parts = append(parts, r.ComposeResult)
	}
	if len(r.ArtifactResult) != 0 {
		parts = append(parts, r.ArtifactResult)
	}
	if len(parts) == 0 {
		return `部署完成`
	}
	return strings.Join(parts, `；`)
}

func (s *Service) executeImageDeploy(ctx context.Context, j *job, reporter *jobReporter, result *jobResult) error {
	reporter.log(ctx, `▶ 接收免源码部署任务 #%d：%s（环境 %s）`, j.RunID, j.DeploymentName, j.DeployEnvironment)
	images := splitImageList(j.DeployImages)
	if len(images) == 0 && len(strings.TrimSpace(j.DeployComposeContent)) != 0 {
		images = parseComposeImages(j.DeployComposeContent)
	}
	if len(images) == 0 && len(strings.TrimSpace(j.DeployComposeContent)) == 0 {
		return fmt.Errorf(`任务未携带镜像列表或内联编排内容`)
	}
	for _, image := range images {
		reporter.log(ctx, `拉取镜像 %s ...`, image)
		taskID, err := containersvc.Svc.PullImageTaskAt(``, image, ``)
		if err != nil {
			return fmt.Errorf(`创建镜像拉取任务失败（%s）: %w`, image, err)
		}
		if err := waitPanelTask(ctx, taskID); err != nil {
			return fmt.Errorf(`拉取镜像失败（%s）: %w`, image, err)
		}
		result.PulledImages = append(result.PulledImages, image)
		reporter.log(ctx, `✔ 镜像已就绪：%s`, image)
	}
	compose := strings.TrimSpace(j.DeployComposeContent)
	if len(compose) != 0 {
		project := fmt.Sprintf(`runner-%d`, j.DeploymentID)
		if j.DeploymentID == 0 {
			project = fmt.Sprintf(`runner-run-%d`, j.RunID)
		}
		reporter.log(ctx, `应用编排项目 %s（docker compose 强制拉取并重建）...`, project)
		taskID, err := applyRunnerCompose(project, compose)
		if err != nil {
			return fmt.Errorf(`更新编排 %s 失败: %w`, project, err)
		}
		if err := waitPanelTask(ctx, taskID); err != nil {
			return fmt.Errorf(`更新编排 %s 失败: %w`, project, err)
		}
		result.ComposeResult = fmt.Sprintf(`重建编排 %s`, project)
		reporter.log(ctx, `✔ 编排项目已更新：%s`, project)
	} else {
		apps := storesvc.StoreSvc.InstalledMatchingImages(images)
		if len(apps) == 0 {
			reporter.log(ctx, `⚠ 未找到引用这些镜像的已安装应用，镜像已拉取但未触发应用更新`)
		}
		for _, app := range apps {
			reporter.log(ctx, `更新应用 %s ...`, app.AppName)
			taskID, err := storesvc.StoreSvc.UpgradeStoreFromRunner(app.Id, ``)
			if err != nil {
				return fmt.Errorf(`触发应用更新失败（%s）: %w`, app.AppName, err)
			}
			if err := waitPanelTask(ctx, taskID); err != nil {
				return fmt.Errorf(`更新应用失败（%s）: %w`, app.AppName, err)
			}
			result.UpdatedApps = append(result.UpdatedApps, app.AppName)
			reporter.log(ctx, `✔ 应用已更新：%s`, app.AppName)
		}
	}
	if url := strings.TrimSpace(j.DeployHealthURL); len(url) != 0 {
		waitSec := j.DeployHealthWaitSec
		if waitSec <= 0 {
			waitSec = 60
		}
		if waitSec > 600 {
			waitSec = 600
		}
		reporter.log(ctx, `健康检查 %s（最多 %d 秒）...`, url, waitSec)
		if err := waitHTTPHealthy(ctx, url, time.Duration(waitSec)*time.Second); err != nil {
			return err
		}
		reporter.log(ctx, `✔ 健康检查通过`)
	}
	return nil
}

func splitImageList(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, item := range fields {
		item = strings.TrimSpace(item)
		if len(item) == 0 {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func parseComposeImages(content string) []string {
	matches := imageLinePattern.FindAllStringSubmatch(content, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) > 1 && !strings.Contains(m[1], `${`) {
			out = append(out, m[1])
		}
	}
	return out
}

func applyRunnerCompose(project, content string) (string, error) {
	items, err := containersvc.Svc.ListComposeProjects()
	if err == nil {
		for _, item := range items {
			if strings.Compare(item.Name, project) == 0 {
				_, taskID, err := containersvc.Svc.SaveComposeFileTaskAt(project, content, ``)
				return taskID, err
			}
		}
	}
	return containersvc.Svc.CreateCompose(project, content)
}

func waitPanelTask(ctx context.Context, taskID string) error {
	timeout := time.NewTimer(30 * time.Minute)
	defer timeout.Stop()
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return fmt.Errorf(`等待面板任务 %s 超时`, taskID)
		case <-ticker.C:
			task, err := tasksvc.Svc.Get(taskID)
			if err != nil {
				continue
			}
			switch task.Status {
			case taskdata.StatusSuccess:
				return nil
			case taskdata.StatusFailed:
				if len(task.ErrorMsg) != 0 {
					return fmt.Errorf(`%s`, task.ErrorMsg)
				}
				return fmt.Errorf(`面板任务 %s 执行失败`, taskID)
			case taskdata.StatusCanceled:
				return fmt.Errorf(`面板任务 %s 已取消`, taskID)
			}
		}
	}
}

func waitHTTPHealthy(ctx context.Context, url string, wait time.Duration) error {
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(wait)
	var lastErr error
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf(`健康检查地址无效: %w`, err)
		}
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				return nil
			}
			lastErr = fmt.Errorf(`HTTP %d`, resp.StatusCode)
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(`健康检查未通过（%s）: %v`, url, lastErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
