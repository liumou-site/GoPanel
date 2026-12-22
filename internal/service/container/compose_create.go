// compose_create.go 创建自定义编排（参考 1Panel 的「编辑器」创建方式）。
//
// 编排项目此前只能从磁盘上已运行的容器 label 被动发现；本文件补齐主动创建：
// 校验名称与重名 → 任务化落盘（新建目录 + 写 compose 文件）→ 解析镜像清单 →
// 逐镜像拉取 → docker compose up -d。编排文件统一落在面板工作目录
// `data/compose/<项目名>/docker-compose.yml`（IsManaged 判定与目录删除的
// 边界校验均要求位于面板工作目录内），项目名即目录名（compose 以目录名
// 推导项目名，与 label 一致）。
package container

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// composeNameMaxLen 编排项目名长度上限（同时是目录段长度上限）
const composeNameMaxLen = 50

// composeNamePattern 编排项目名（即目录名）：小写字母数字开头，可含 - _ .
var composeNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,49}$`)

// composeCustomFileNames 目录下认可的 compose 文件名（按优先级）
var composeCustomFileNames = []string{`docker-compose.yml`, `compose.yaml`, `docker-compose.yaml`, `compose.yml`}

// composeCustomRoot 自定义编排根目录（面板工作目录内）
func composeCustomRoot() string {
	return filepath.Join(util.PanelWorkDir(), `data`, `compose`)
}

// composeCustomDir 项目目录 `<root>/<项目名>`
func composeCustomDir(name string) string {
	return filepath.Join(composeCustomRoot(), name)
}

// composeCustomPath 项目 compose 文件路径（固定 docker-compose.yml）
func composeCustomPath(name string) string {
	return filepath.Join(composeCustomDir(name), `docker-compose.yml`)
}

// safeComposeCustomDir 返回项目目录，并确认目录名是合法项目名且确实落在
// data/compose 之下。用于「容器 label 缺失时按约定路径回退」的场景：外部
// 编排项目名来自 Docker label，不能直接拼路径，否则 `..` 可穿越到面板任意目录。
func safeComposeCustomDir(project string) (string, bool) {
	project = strings.TrimSpace(project)
	if !composeNamePattern.MatchString(project) {
		return ``, false
	}
	root, err := filepath.Abs(composeCustomRoot())
	if err != nil {
		return ``, false
	}
	dir, err := filepath.Abs(composeCustomDir(project))
	if err != nil {
		return ``, false
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.Compare(rel, `..`) == 0 || strings.HasPrefix(rel, `..`+string(filepath.Separator)) {
		return ``, false
	}
	return dir, true
}

// composeCustomFile 项目目录内实际存在的 compose 文件路径（无则空串）
func composeCustomFile(dir string) string {
	for _, name := range composeCustomFileNames {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ``
}

// normalizeComposeName 归一项目名：去空白、转小写
func normalizeComposeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// validateComposeNameAndYAML 名称与内容的纯校验（不触 Docker）：归一名称、
// 合法性、内容大小与 YAML 语法。返回归一后的项目名。
func validateComposeNameAndYAML(name, content string) (string, error) {
	name = normalizeComposeName(name)
	if strings.Compare(name, ``) == 0 {
		return ``, fmt.Errorf(`编排项目名不能为空`)
	}
	if !composeNamePattern.MatchString(name) {
		return ``, fmt.Errorf(`编排项目名不合法（小写字母或数字开头，仅含小写字母、数字、- _ .，最长 %d 字符）`, composeNameMaxLen)
	}
	if len(content) > composeSaveMaxBytes {
		return ``, fmt.Errorf(`编排文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	if strings.Compare(strings.TrimSpace(content), ``) == 0 {
		return ``, fmt.Errorf(`编排内容不能为空`)
	}
	var raw interface{}
	if err := yaml.Unmarshal([]byte(content), &raw); err != nil {
		return ``, fmt.Errorf(`YAML 语法错误: %v`, err)
	}
	return name, nil
}

// validateComposeCreate 校验创建参数：名称与内容 + 重名（运行中项目 / 磁盘目录）。
func (s *Service) validateComposeCreate(name, content string) (string, error) {
	name, err := validateComposeNameAndYAML(name, content)
	if err != nil {
		return ``, err
	}
	// 重名：同名编排项目已存在（含仅磁盘存在、尚未起容器的）
	existing, err := s.ListComposeProjects()
	if err != nil {
		return ``, fmt.Errorf(`查询编排项目失败: %v`, err)
	}
	for _, item := range existing {
		if strings.Compare(item.Name, name) == 0 {
			return ``, fmt.Errorf(`编排项目 %s 已存在`, name)
		}
	}
	if _, err := os.Stat(composeCustomDir(name)); err == nil {
		return ``, fmt.Errorf(`编排目录已存在：%s`, composeCustomDir(name))
	}
	return name, nil
}

// CreateCompose 创建自定义编排：校验通过后创建后台任务（建目录写文件 →
// 解析镜像 → 拉取 → up -d），返回任务 ID 供弹窗与任务中心轮询。
// 同名编排的并发创建由任务防重入（ResourceUuid=项目名）约束。
func (s *Service) CreateCompose(name, content string) (string, error) {
	return s.CreateComposeAt(name, content, ``)
}

// CreateComposeAt 在指定引擎上创建自定义编排（默认引擎留空）。
func (s *Service) CreateComposeAt(name, content, endpoint string) (string, error) {
	return s.CreateComposeFor(name, content, endpoint, ``)
}

// CreateComposeFor 按「端点优先、引擎类型兜底」确定新建编排的目标引擎。
func (s *Service) CreateComposeFor(name, content, endpoint, engine string) (string, error) {
	name, err := s.validateComposeCreate(name, content)
	if err != nil {
		return ``, err
	}
	target, err := s.resolveCreateTarget(endpoint, engine)
	if err != nil {
		return ``, err
	}
	if _, _, err := newComposeRunnerAt(target).resolveBinary(); err != nil {
		return ``, fmt.Errorf(`宿主环境缺少可用的 compose 命令，无法创建编排`)
	}
	tc := &composeTaskContext{project: name, content: content, configPath: composeCustomPath(name), target: target}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateComposeCreate,
		Name:         fmt.Sprintf(`创建编排 [%s]`, name),
		ResourceUuid: composeTaskKey(target.Endpoint, name),
	},
		tasksvc.Step{Name: `写入编排文件`, Fn: taskStepCreateComposeDir(tc)},
		tasksvc.Step{Name: `解析镜像清单`, Fn: taskStepResolveImages(tc)},
		tasksvc.Step{Name: `拉取镜像`, Fn: taskStepPullImages(tc, s)},
		tasksvc.Step{Name: `启动服务`, Fn: taskStepUpCreate(tc)},
	)
}

// taskStepCreateComposeDir 创建编排目录并写入 compose 文件（任务内落盘：
// 防重入拒绝时不会误建目录）。
func taskStepCreateComposeDir(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := os.MkdirAll(composeCustomDir(tc.project), 0o750); err != nil {
			return fmt.Errorf(`创建编排目录失败: %v`, err)
		}
		if err := os.WriteFile(tc.configPath, []byte(tc.content), 0o600); err != nil {
			return fmt.Errorf(`写入编排文件失败: %v`, err)
		}
		r.Logf(`编排文件已写入：%s`, tc.configPath)
		if err := writeComposeCreateVars(tc.project, tc.variables); err != nil {
			return err
		}
		if len(tc.variables) > 0 {
			r.Logf(`环境变量已写入：%s（%d 项）`, envfile.ManualEnvPath(composeCustomDir(tc.project)), len(tc.variables))
		}
		return nil
	}
}

// taskStepUpCreate 首次启动服务：docker compose up -d（新编排无需 --force-recreate）。
//
// ⚠️ 不再手动回放命令输出：runInTask → rt.Exec 已把输出逐行写进任务日志，
// 再回放一遍会让每一行出现两次（与 compose_task.go 的 taskStepRecreate 同坑）。
func taskStepUpCreate(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := newComposeRunnerAt(tc.target).runInTask(ctx, composeUpTimeout, composeUpArgv(tc.configPath), r); err != nil {
			return fmt.Errorf(`启动服务失败: %v`, err)
		}
		r.SetResult(`编排 [%s] 创建完成`, tc.project)
		Svc.InvalidateInfo()
		return nil
	}
}

// scanCustomComposeProjects 扫描自定义编排根目录，补充「磁盘上有编排文件但
// 当前无容器」的项目（启动失败 / 容器已删除的自定义编排也要可见可编辑）。
// 与容器 label 聚合结果重名的项目跳过（label 口径信息更全）。
func scanCustomComposeProjects(existing map[string]struct{}) []ComposeItem {
	entries, err := os.ReadDir(composeCustomRoot())
	if err != nil {
		// 目录不存在 = 尚未创建过自定义编排，属正常现象
		logger.Debug(`自定义编排目录不存在，跳过扫描`, zap.String(`dir`, composeCustomRoot()))
		return nil
	}
	out := []ComposeItem{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, dup := existing[entry.Name()]; dup {
			continue
		}
		file := composeCustomFile(filepath.Join(composeCustomRoot(), entry.Name()))
		if strings.Compare(file, ``) == 0 {
			continue
		}
		createdAt := int64(0)
		if info, err := entry.Info(); err == nil {
			createdAt = info.ModTime().Unix()
		}
		out = append(out, ComposeItem{
			Name:        entry.Name(),
			Status:      `stopped`,
			ConfigFiles: []string{file},
			CreatedAt:   createdAt,
			IsManaged:   true,
		})
	}
	return out
}
