// container_ids.go 维护 LXC 容器的面板数字 ID。
//
// 数字 ID 与容器名解耦：创建时从 100 开始自增分配，已有容器首次列出时
// 自动补充；重命名保持 ID 不变，删除只释放映射、不回退自增水位。映射存
// 在 LXC 数据根目录下的隐藏 JSON 文件，避免引入数据库依赖，也避免被
// lxc-ls 当成容器目录。
package lxcapi

import (
	"fmt"
	"path/filepath"
	"sync"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"
)

const containerIDStateName = containerdata.ContainerIDStateFile

var containerIDMu sync.Mutex

func containerIDRepo() *containerrepo.IDRepo {
	return containerrepo.NewIDRepo(filepath.Join(lxcPath(), containerIDStateName))
}

// readContainerIDState 从仓储读取并校正业务状态；文件不存在时从 100 开始。
func readContainerIDState() (containerdata.ContainerIDState, error) {
	st, err := containerIDRepo().Load()
	if err != nil {
		return st, err
	}
	if st.NextID < containerdata.ContainerIDStart {
		st.NextID = containerdata.ContainerIDStart
	}
	// 修复手工编辑/旧版本留下的非法值与水位落后。
	maxID := containerdata.ContainerIDStart - 1
	for name, id := range st.IDs {
		if id <= 0 || name == `` {
			delete(st.IDs, name)
			continue
		}
		if id > maxID {
			maxID = id
		}
	}
	if st.NextID <= maxID {
		st.NextID = maxID + 1
	}
	return st, nil
}

func saveContainerIDState(st containerdata.ContainerIDState) error {
	if st.NextID < containerdata.ContainerIDStart {
		st.NextID = containerdata.ContainerIDStart
	}
	return containerIDRepo().Save(st)
}

// ensureContainerIDs 为列表内所有容器补齐 ID；返回当前映射。
func ensureContainerIDs(names []string) (map[string]int64, error) {
	containerIDMu.Lock()
	defer containerIDMu.Unlock()
	st, err := readContainerIDState()
	if err != nil {
		return nil, err
	}
	changed := false
	for _, name := range names {
		if name == `` {
			continue
		}
		if _, ok := st.IDs[name]; ok {
			continue
		}
		st.IDs[name] = st.NextID
		st.NextID++
		changed = true
	}
	if changed {
		if err := saveContainerIDState(st); err != nil {
			return nil, err
		}
	}
	return st.IDs, nil
}

// pruneContainerIDs 删除已经不存在的容器映射；自增水位不回退，避免复用 ID。
func pruneContainerIDs(names []string) error {
	containerIDMu.Lock()
	defer containerIDMu.Unlock()
	st, err := readContainerIDState()
	if err != nil {
		return err
	}
	valid := make(map[string]bool, len(names))
	for _, name := range names {
		valid[name] = true
	}
	changed := false
	for name := range st.IDs {
		if !valid[name] {
			delete(st.IDs, name)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return saveContainerIDState(st)
}

// containerID 返回单个容器的 ID，不存在时即时分配。
func containerID(name string) (int64, error) {
	ids, err := ensureContainerIDs([]string{name})
	if err != nil {
		return 0, err
	}
	return ids[name], nil
}

// renameContainerID 重命名时把 ID 从旧名字迁移到新名字。
func renameContainerID(oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	containerIDMu.Lock()
	defer containerIDMu.Unlock()
	st, err := readContainerIDState()
	if err != nil {
		return err
	}
	id, ok := st.IDs[oldName]
	if !ok {
		id = st.NextID
		st.NextID++
	}
	if existing, exists := st.IDs[newName]; exists && existing != id {
		return fmt.Errorf(`新容器名 %s 已关联 ID %d`, newName, existing)
	}
	delete(st.IDs, oldName)
	st.IDs[newName] = id
	return saveContainerIDState(st)
}

// releaseContainerID 删除容器后移除映射；水位保留，下一次创建继续递增。
func releaseContainerID(name string) error {
	containerIDMu.Lock()
	defer containerIDMu.Unlock()
	st, err := readContainerIDState()
	if err != nil {
		return err
	}
	if _, ok := st.IDs[name]; !ok {
		return nil
	}
	delete(st.IDs, name)
	return saveContainerIDState(st)
}
