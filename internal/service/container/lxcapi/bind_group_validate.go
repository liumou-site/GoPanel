// bind_group_validate.go 绑定组条目的路径规范化与去重校验。
package lxcapi

import (
	"errors"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// 绑定组条目数量上限，避免一次应用重启写入过多配置。
const maxBindGroupItems = 64

// NormalizeBindGroupBinds 规范化绑定组条目：路径必须是已存在的宿主机目录，
// 容器内路径必须是绝对路径，且组内不能有重复源目录或重复目标路径。
func NormalizeBindGroupBinds(binds []containermodel.LXCBindMount) ([]containermodel.LXCBindMount, error) {
	if len(binds) == 0 {
		return nil, errors.New(`绑定组至少需要一条目录绑定`)
	}
	if len(binds) > maxBindGroupItems {
		return nil, errors.New(`绑定组最多支持 64 条目录绑定`)
	}
	sources := make(map[string]bool, len(binds))
	targets := make(map[string]bool, len(binds))
	out := make([]containermodel.LXCBindMount, 0, len(binds))
	for _, bind := range binds {
		source, err := normalizeBindSource(bind.Source, true)
		if err != nil {
			return nil, err
		}
		target, err := normalizeDiskTarget(bind.Target)
		if err != nil {
			return nil, err
		}
		if sources[source] {
			return nil, errors.New(`绑定组中宿主机目录 ` + source + ` 重复`)
		}
		if targets[target] {
			return nil, errors.New(`绑定组中容器内路径 ` + target + ` 重复`)
		}
		sources[source] = true
		targets[target] = true
		out = append(out, containermodel.LXCBindMount{Source: source, Target: target, ReadOnly: bind.ReadOnly})
	}
	return out, nil
}
