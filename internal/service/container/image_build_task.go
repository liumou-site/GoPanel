// image_build_task.go 从宿主机目录构建镜像的后台任务。
//
// 为什么用后台任务：一次构建可能持续几分钟到几十分钟，还会产生大量
// 构建日志，同步 HTTP 请求既无法稳定展示进度，也容易被代理超时截断。
// 这里把上下文目录打成 tar 交给 Docker Engine 的 /build 接口，构建输出
// 逐行写入任务日志；任务结束后镜像即落在目标引擎中。
package container

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"github.com/moby/moby/client"
)

const (
	// maxBuildContextBytes 构建上下文上限（防误选整块数据盘导致长时间读盘）。
	maxBuildContextBytes int64 = 4 << 30
	// maxBuildContextFiles 上下文文件数上限，避免误选海量小文件目录。
	maxBuildContextFiles = 100000
)

// imageBuildStepContext 构建任务的共享入参。
type imageBuildStepContext struct {
	svc      *Service
	options  containerdata.ImageBuildOptions
	endpoint string
}

// BuildImageTask 校验入参并创建镜像构建后台任务，立即返回任务 ID。
func (s *Service) BuildImageTask(options containerdata.ImageBuildOptions) (string, error) {
	normalized, err := normalizeImageBuildOptions(options)
	if err != nil {
		return ``, err
	}
	target, err := resolveEngineTarget(normalized.Endpoint)
	if err != nil {
		return ``, err
	}
	if capability, cerr := s.EngineCapabilities(target.Kind, target.Endpoint); cerr != nil {
		return ``, cerr
	} else if f, ok := capability.Features[containerdata.CapImageBuild]; !ok || !f.Enabled {
		reason := `当前引擎不支持镜像构建`
		if f.Reason != `` {
			reason = f.Reason
		}
		return ``, errors.New(reason)
	}
	tc := &imageBuildStepContext{svc: s, options: normalized, endpoint: target.Endpoint}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImageBuild,
		Name:         fmt.Sprintf(`构建镜像 [%s]`, normalized.Tags[0]),
		ResourceUuid: target.Endpoint + `#build#` + normalized.Tags[0],
	}, tasksvc.Step{Name: `构建镜像`, Fn: tc.stepBuild})
}

// normalizeImageBuildOptions 收敛构建入参：上下文必须是宿主机绝对目录，
// Dockerfile 必须位于上下文内，标签与构建参数去空白并做基础合法性检查。
func normalizeImageBuildOptions(options containerdata.ImageBuildOptions) (containerdata.ImageBuildOptions, error) {
	root := strings.TrimSpace(options.ContextPath)
	if root == `` {
		return options, errors.New(`构建上下文目录不能为空`)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return options, fmt.Errorf(`构建上下文路径非法: %w`, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return options, fmt.Errorf(`构建上下文目录不可读: %w`, err)
	}
	if !info.IsDir() {
		return options, fmt.Errorf(`构建上下文必须是目录: %s`, abs)
	}
	options.ContextPath = abs

	dockerfile := strings.TrimSpace(options.Dockerfile)
	if dockerfile == `` {
		dockerfile = `Dockerfile`
	}
	clean := filepath.Clean(dockerfile)
	if filepath.IsAbs(clean) || clean == `..` || strings.HasPrefix(clean, `..`+string(filepath.Separator)) {
		return options, errors.New(`Dockerfile 必须是构建上下文内的相对路径`)
	}
	options.Dockerfile = filepath.ToSlash(clean)

	tags := make([]string, 0, len(options.Tags))
	seen := map[string]bool{}
	for _, raw := range options.Tags {
		tag := strings.TrimSpace(raw)
		if tag == `` {
			continue
		}
		if err := validateImageBuildTag(tag); err != nil {
			return options, err
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	if len(tags) == 0 {
		return options, errors.New(`至少需要一个镜像标签，例如 app:latest`)
	}
	options.Tags = tags

	args := make([]containerdata.ImageBuildArg, 0, len(options.BuildArgs))
	keys := map[string]bool{}
	for _, kv := range options.BuildArgs {
		key := strings.TrimSpace(kv.Key)
		if key == `` {
			return options, errors.New(`构建参数名不能为空`)
		}
		if keys[key] {
			return options, fmt.Errorf(`构建参数重复: %s`, key)
		}
		keys[key] = true
		args = append(args, containerdata.ImageBuildArg{Key: key, Value: kv.Value})
	}
	options.BuildArgs = args
	options.Target = strings.TrimSpace(options.Target)
	return options, nil
}

// validateImageBuildTag 只拦会破坏请求或日志的字符；引用格式最终由引擎判定。
func validateImageBuildTag(tag string) error {
	if len(tag) > 255 {
		return errors.New(`镜像标签过长（最多 255 字符）`)
	}
	if strings.Contains(tag, `://`) {
		return fmt.Errorf(`镜像标签不能带协议头: %s`, tag)
	}
	if strings.ContainsAny(tag, " \t\r\n\"'\\`$&|;<>()[]{}!^*") {
		return fmt.Errorf(`镜像标签含非法字符: %s`, tag)
	}
	return nil
}

// stepBuild 打包上下文并调用 Engine 的镜像构建接口，逐行回传构建日志。
func (tc *imageBuildStepContext) stepBuild(ctx context.Context, r *tasksvc.Runner) error {
	path, size, files, err := writeBuildContextTar(tc.options.ContextPath, tc.options.Dockerfile)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	r.Logf(`构建上下文已打包：%d 个文件，%s`, files, humanBytes(size))

	f, err := os.Open(path) // #nosec G304 -- path 为本包创建并返回的构建上下文临时 tar
	if err != nil {
		return fmt.Errorf(`打开构建上下文失败: %w`, err)
	}
	defer func() { _ = f.Close() }()

	cli, err := newClientAt(tc.endpoint)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()

	buildArgs := map[string]*string{}
	for _, kv := range tc.options.BuildArgs {
		value := kv.Value
		buildArgs[kv.Key] = &value
	}
	r.Command(fmt.Sprintf(`POST /build (Dockerfile=%s)`, tc.options.Dockerfile))
	result, err := cli.ImageBuild(ctx, f, client.ImageBuildOptions{
		Tags:       tc.options.Tags,
		Dockerfile: tc.options.Dockerfile,
		BuildArgs:  buildArgs,
		NoCache:    tc.options.NoCache,
		PullParent: tc.options.Pull,
		Target:     tc.options.Target,
	})
	if err != nil {
		return fmt.Errorf(`提交镜像构建失败: %w`, err)
	}
	defer func() { _ = result.Body.Close() }()

	if err := pumpBuildOutput(result.Body, r); err != nil {
		return err
	}
	Svc.InvalidateInfo()
	r.SetResult(`镜像构建完成：%s`, strings.Join(tc.options.Tags, `, `))
	return nil
}

// buildMessage Docker /build 的流式 JSON 行。
type buildMessage struct {
	Stream      string `json:"stream"`
	Status      string `json:"status"`
	Error       string `json:"error"`
	ErrorDetail struct {
		Message string `json:"message"`
	} `json:"errorDetail"`
}

// pumpBuildOutput 读取构建输出：普通输出写日志，错误信息收集后整体返回。
func pumpBuildOutput(body io.Reader, r *tasksvc.Runner) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	lastError := ``
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == `` {
			continue
		}
		var msg buildMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			r.Logf(`%s`, line)
			continue
		}
		if detail := strings.TrimSpace(msg.ErrorDetail.Message); detail != `` {
			lastError = detail
			r.Logf(`✗ %s`, detail)
			continue
		}
		if msg.Error != `` {
			lastError = strings.TrimSpace(msg.Error)
			r.Logf(`✗ %s`, lastError)
			continue
		}
		if msg.Stream != `` {
			for _, raw := range strings.Split(strings.TrimRight(msg.Stream, "\r\n"), "\n") {
				line := strings.TrimRight(raw, "\r")
				r.Logf(`%s`, line)
				if done, total, ok := parseBuildStepProgress(line); ok {
					r.SetStepProgress(done, total)
				}
			}
		}
		if msg.Status != `` {
			r.Logf(`%s`, msg.Status)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf(`读取构建输出失败: %w`, err)
	}
	if lastError != `` {
		return fmt.Errorf(`镜像构建失败: %s`, lastError)
	}
	return nil
}

// parseBuildStepProgress 解析 Docker 传统构建流里的 "Step 3/8 : ..." 行，
// 折算为步骤内进度；BuildKit 输出无固定步骤格式时返回 false。
func parseBuildStepProgress(line string) (int, int, bool) {
	const prefix = `Step `
	if !strings.HasPrefix(line, prefix) {
		return 0, 0, false
	}
	rest := strings.TrimPrefix(line, prefix)
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return 0, 0, false
	}
	done, err := strconv.Atoi(rest[:slash])
	if err != nil || done <= 0 {
		return 0, 0, false
	}
	tail := rest[slash+1:]
	if space := strings.IndexAny(tail, " :"); space >= 0 {
		tail = tail[:space]
	}
	total, err := strconv.Atoi(tail)
	if err != nil || total <= 0 || done > total {
		return 0, 0, false
	}
	return done, total, true
}
