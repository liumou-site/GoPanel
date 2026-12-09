// config_path_effective.go 生效路径的解析（自定义 > 自动探测 > 默认值）。
// 从 config_path.go 抽离以控制单文件行数。
package configpath

import (
	"strings"

	configpathdata "cnb.cool/liumou178/GoPanel/internal/model/configpath"
)

// ReservePath 解析单个路径的生效值，优先级：自定义 > 自动探测 > 默认值
func ReservePath(serverKind, pathKind string) configpathdata.PathCandidate {
	key := PathKey(serverKind, pathKind)
	data := loadConfigPathData()
	if data == nil {
		data = &configPathData{Paths: map[string]string{}}
	}
	candidate := configpathdata.PathCandidate{
		Key:         key,
		ServerKind:  serverKind,
		PathKind:    pathKind,
		Candidates:  AutoDetectCandidates(serverKind, pathKind),
		DefaultPath: defaultPaths()[key],
	}
	// 容器形态候选附在原生候选之后展示（透明化来源；命中优先级见 DetectPath）
	candidate.Candidates = append(candidate.Candidates, containerDirCandidates(serverKind, pathKind)...)
	switch custom := strings.TrimSpace(data.Paths[key]); {
	case strings.Compare(custom, ``) != 0:
		candidate.Path = custom
		candidate.Source = sourceCustom
	default:
		if data.Detect {
			if detected, ok := DetectPath(serverKind, pathKind); ok {
				candidate.Path = detected
				candidate.Source = sourceAuto
				candidate.AutoDetect = true
			}
		}
		if strings.Compare(candidate.Path, ``) == 0 {
			candidate.Path = candidate.DefaultPath
			candidate.Source = sourceDefault
		}
	}
	candidate.Exists = PathExists(candidate.Path)
	return candidate
}

// CustomPath 返回已保存的自定义路径（未配置返回空字符串）
func CustomPath(serverKind, pathKind string) string {
	data := loadConfigPathData()
	if data == nil {
		return ``
	}
	return strings.TrimSpace(data.Paths[PathKey(serverKind, pathKind)])
}

// EffectivePaths 返回面板当前生效的完整路径集合
func EffectivePaths() configpathdata.Paths {
	data := loadConfigPathData()
	if data == nil {
		data = &configPathData{Paths: map[string]string{}}
	}
	paths := configpathdata.Paths{
		Custom:     map[string]string{},
		Candidates: map[string][]string{},
		Detail:     map[string]configpathdata.PathCandidate{},
		Detected:   DetectAll(),
		AutoDetect: data.Detect,
	}
	paths.DetectedCount = len(paths.Detected)
	for key, value := range data.Paths {
		if strings.Compare(strings.TrimSpace(value), ``) != 0 {
			paths.Custom[key] = value
		}
	}
	for _, serverKind := range ServerKinds() {
		configCandidate := ReservePath(serverKind, PathKindConfig)
		htmlCandidate := ReservePath(serverKind, PathKindHTML)
		service := configpathdata.ServicePaths{
			ServerKind:     serverKind,
			ConfigDir:      configCandidate.Path,
			HTMLDir:        htmlCandidate.Path,
			ConfigSource:   configCandidate.Source,
			HTMLSource:     htmlCandidate.Source,
			ConfigDetected: configCandidate.AutoDetect,
			HTMLDetected:   htmlCandidate.AutoDetect,
		}
		switch serverKind {
		case ServerKindNginx:
			paths.Nginx = service
		case ServerKindOpenResty:
			paths.OpenResty = service
		default:
			paths.Caddy = service
		}
		paths.Detail[configCandidate.Key] = configCandidate
		paths.Detail[htmlCandidate.Key] = htmlCandidate
		for _, candidate := range []configpathdata.PathCandidate{configCandidate, htmlCandidate} {
			paths.Candidates[candidate.Key] = candidate.Candidates
		}
	}
	return paths
}
