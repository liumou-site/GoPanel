// store_installed_engine.go 已安装容器应用的归属引擎解析。
//
// 安装记录只保存工作目录与部署类型，没有引擎字段。列表读路径按 compose
// 项目配置路径（兜底按项目名）匹配实际归属引擎，未命中编排项目时再按容器
// 引用解析；解析不写库，保证多引擎下卡片能显示真实引擎标签。
package service

import (
	"path/filepath"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"go.uber.org/zap"
)

// fillInstalledEngines 为容器类型的已安装应用补全 Engine / EngineOwner。
// 只解析当前视图缺少引擎且非二进制 / 原生包的记录；单个应用解析失败保持空。
func fillInstalledEngines(views []*storedata.InstalledView) {
	targets := pendingInstalledEngineViews(views)
	if len(targets) == 0 {
		return
	}
	projects, err := containersvc.Svc.ListComposeProjects()
	if err != nil {
		logger.Warn(`读取编排项目列表失败，改为按容器引用解析已安装应用引擎`, zap.Error(err))
		projects = nil
	}
	unmatched := fillInstalledEnginesFromProjects(targets, projects)
	for _, view := range unmatched {
		target, terr := containersvc.ResolveContainerTarget(view.Ident)
		if terr != nil {
			applyDefaultInstalledEngine(view)
			continue
		}
		applyInstalledEngineTarget(view, target)
	}
}

// applyInstalledEngineTarget 把解析到的运行时目标写入视图。
func applyInstalledEngineTarget(view *storedata.InstalledView, target containersvc.RuntimeTarget) {
	if view == nil {
		return
	}
	view.Engine = target.Kind
	view.EngineOwner = target.Owner
	view.EngineEndpoint = target.Endpoint
}

// applyDefaultInstalledEngine 容器引用尚未落盘（如安装后未启动）时按默认引擎兜底。
func applyDefaultInstalledEngine(view *storedata.InstalledView) {
	endpoint, _, err := containersvc.ResolveEndpoint()
	if err != nil || strings.TrimSpace(endpoint) == `` {
		return
	}
	target, err := containersvc.TargetByEndpoint(endpoint)
	if err != nil {
		return
	}
	applyInstalledEngineTarget(view, target)
}

// pendingInstalledEngineViews 返回还需要解析引擎归属的容器应用视图。
func pendingInstalledEngineViews(views []*storedata.InstalledView) []*storedata.InstalledView {
	out := make([]*storedata.InstalledView, 0, len(views))
	for _, view := range views {
		if view == nil || strings.TrimSpace(view.Engine) != "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(view.Type))
		if kind == StoreTypeBinary || kind == StoreTypePackage {
			continue
		}
		out = append(out, view)
	}
	return out
}

// fillInstalledEnginesFromProjects 按 compose 项目归属填充引擎字段，
// 返回未匹配到编排项目的视图供调用方继续按容器引用解析。
func fillInstalledEnginesFromProjects(views []*storedata.InstalledView,
	projects []containersvc.ComposeItem) []*storedata.InstalledView {
	index := newInstalledProjectIndex(projects)
	unmatched := make([]*storedata.InstalledView, 0, len(views))
	for _, view := range views {
		project, ok := index.match(view)
		if !ok {
			unmatched = append(unmatched, view)
			continue
		}
		applyInstalledEngineTarget(view, containersvc.RuntimeTarget{
			Endpoint: project.Endpoint, Kind: project.Engine, Owner: project.Owner,
		})
	}
	return unmatched
}

// installedProjectIndex compose 项目匹配索引：配置文件绝对路径优先，
// 项目名仅在唯一时兜底（同名项目可能同时存在于多个引擎）。
type installedProjectIndex struct {
	byComposePath map[string]containersvc.ComposeItem
	byName        map[string][]containersvc.ComposeItem
}

func newInstalledProjectIndex(projects []containersvc.ComposeItem) *installedProjectIndex {
	index := &installedProjectIndex{
		byComposePath: make(map[string]containersvc.ComposeItem, len(projects)),
		byName:        make(map[string][]containersvc.ComposeItem, len(projects)),
	}
	for _, project := range projects {
		for _, cfg := range project.ConfigFiles {
			key := cleanInstalledComposePath(cfg)
			if key == `` {
				continue
			}
			if _, exists := index.byComposePath[key]; !exists {
				index.byComposePath[key] = project
			}
		}
		name := strings.TrimSpace(project.Name)
		if name != `` {
			index.byName[name] = append(index.byName[name], project)
		}
	}
	return index
}

func cleanInstalledComposePath(path string) string {
	path = strings.TrimSpace(path)
	if path == `` {
		return ``
	}
	return filepath.Clean(path)
}

func (index *installedProjectIndex) match(view *storedata.InstalledView) (containersvc.ComposeItem, bool) {
	workDir := strings.TrimSpace(view.WorkDirAbs)
	if workDir == `` {
		workDir = absStorePath(view.WorkDir)
	}
	if workDir != `` {
		composePath := filepath.Join(workDir, `compose.yaml`)
		if project, ok := index.byComposePath[filepath.Clean(composePath)]; ok {
			return project, true
		}
		if project, ok := index.uniqueByName(filepath.Base(workDir)); ok {
			return project, true
		}
	}
	if strings.TrimSpace(view.Ident) != `` {
		return index.uniqueByName(strings.TrimSpace(view.Ident))
	}
	return containersvc.ComposeItem{}, false
}

func (index *installedProjectIndex) uniqueByName(name string) (containersvc.ComposeItem, bool) {
	items := index.byName[name]
	if len(items) != 1 {
		return containersvc.ComposeItem{}, false
	}
	return items[0], true
}
