package container

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// IDRepo 容器数字 ID 映射文件仓储。
//
// 按 LXC 数据根目录下的 JSON 文件持久化，不依赖数据库；只负责读写，
// 分配、补齐、重命名迁移等业务规则由服务层负责。
type IDRepo struct {
	path string
}

// NewIDRepo 创建指定路径的 ID 仓储。
func NewIDRepo(path string) *IDRepo { return &IDRepo{path: path} }

// Load 读取状态；文件不存在时返回从 100 开始的空状态。
func (r *IDRepo) Load() (containerdata.ContainerIDState, error) {
	st := containerdata.NewContainerIDState()
	// #nosec G304 -- 路径由 LXC 数据根目录拼接收敛，非请求入参直传。
	b, err := os.ReadFile(r.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, fmt.Errorf(`容器 ID 状态文件损坏: %w`, err)
	}
	if st.IDs == nil {
		st.IDs = map[string]int64{}
	}
	return st, nil
}

// Save 原子写入状态（临时文件 + rename）。
func (r *IDRepo) Save(st containerdata.ContainerIDState) error {
	data, err := json.MarshalIndent(st, ``, `  `)
	if err != nil {
		return err
	}
	dir := filepath.Dir(r.path)
	tmp, err := os.CreateTemp(dir, `.gopanel-container-ids-*.tmp`)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil { // #nosec G302 -- 仅 root 可读写的 ID 状态文件。
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, r.path)
}
