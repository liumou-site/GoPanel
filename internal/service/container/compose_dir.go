// compose_dir.go 编排项目目录浏览与文件读取（路径越界防护）。
package container

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

// DirEntry 目录浏览条目。
type DirEntry struct {
	Name    string    `json:"name"`     // 条目名
	IsDir   bool      `json:"is_dir"`   // 是否为目录
	Size    int64     `json:"size"`     // 文件大小（字节）
	Mode    string    `json:"mode"`     // 权限模式字符串
	ModTime time.Time `json:"mod_time"` // 最近修改时间
}

// ComposeDirView 编排项目目录浏览视图。
type ComposeDirView struct {
	Name    string     `json:"name"`    // 项目名
	Dir     string     `json:"dir"`     // 当前所在子目录（相对项目目录，根为 "."）
	Entries []DirEntry `json:"entries"` // 目录条目列表
}

// ListComposeDir 浏览编排项目目录（sub 为相对子路径，禁止逃逸到项目目录之外）。
func (s *Service) ListComposeDir(project, sub string) (*ComposeDirView, error) {
	return s.ListComposeDirAt(project, sub, ``)
}

// ListComposeDirAt 浏览指定引擎上编排项目的目录。
func (s *Service) ListComposeDirAt(project, sub, endpoint string) (*ComposeDirView, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return nil, fmt.Errorf(`项目名不能为空`)
	}
	root, err := s.composeDirHostAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(root, ``) == 0 {
		return nil, fmt.Errorf(`未找到编排项目 %s 的配置文件`, project)
	}
	target, err := safeJoin(root, sub)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf(`读取目录失败: %v`, err)
	}
	out := &ComposeDirView{Name: project, Dir: cleanRel(sub), Entries: []DirEntry{}}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), `.`) {
			continue // 跳过隐藏文件（含 .env 单独在环境变量 Tab 编辑）
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out.Entries = append(out.Entries, DirEntry{
			Name:    e.Name(),
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		if out.Entries[i].IsDir != out.Entries[j].IsDir {
			return out.Entries[i].IsDir // 目录在前
		}
		return strings.ToLower(out.Entries[i].Name) < strings.ToLower(out.Entries[j].Name)
	})
	return out, nil
}

// ReadComposeFileView 编排目录下文件内容视图。
type ReadComposeFileView struct {
	Name    string `json:"name"`     // 项目名
	SubPath string `json:"sub_path"` // 文件相对路径
	Size    int64  `json:"size"`     // 文件大小（字节）
	Content string `json:"content"`  // 文件文本内容
}

// ReadComposeFile 读取编排项目目录下指定相对路径的文本文件（大小受限）。
func (s *Service) ReadComposeFile(project, sub string) (*ReadComposeFileView, error) {
	return s.ReadComposeFileAt(project, sub, ``)
}

// ReadComposeFileAt 读取指定引擎上编排项目目录内的文本文件。
func (s *Service) ReadComposeFileAt(project, sub, endpoint string) (*ReadComposeFileView, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return nil, fmt.Errorf(`项目名不能为空`)
	}
	root, err := s.composeDirHostAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(root, ``) == 0 {
		return nil, fmt.Errorf(`未找到编排项目 %s 的配置文件`, project)
	}
	target, err := safeJoin(root, sub)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf(`文件不存在: %v`, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf(`%s 是目录，不是文件`, sub)
	}
	if info.Size() > composeSaveMaxBytes {
		return nil, fmt.Errorf(`文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	// #nosec G304 -- 目标路径已经过 safeJoin 越界校验
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf(`读取文件失败: %v`, err)
	}
	return &ReadComposeFileView{Name: project, SubPath: cleanRel(sub), Size: info.Size(), Content: string(data)}, nil
}

// safeJoin 把相对子路径拼到 root 下并确保不越界（禁止 ../ 逃逸到 root 之外）。
// 使用 path（POSIX）处理，保证容器运行时与本机测试行为一致。
func safeJoin(root, sub string) (string, error) {
	root = strings.TrimRight(root, `/`)
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	if strings.Compare(sub, ``) == 0 || strings.Compare(sub, `.`) == 0 {
		return root, nil
	}
	clean := path.Clean(path.Join(root, sub))
	if strings.Compare(clean, root) != 0 && !strings.HasPrefix(clean, root+`/`) {
		return ``, fmt.Errorf(`非法路径: 不允许访问项目目录之外`)
	}
	return clean, nil
}

// cleanRel 规范化子路径显示（空或 "." 显示为空，统一正斜杠）。
func cleanRel(sub string) string {
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	if strings.Compare(sub, ``) == 0 || strings.Compare(sub, `.`) == 0 {
		return ``
	}
	clean := path.Clean(sub)
	if strings.Compare(clean, `.`) == 0 || strings.Compare(clean, `/`) == 0 {
		return ``
	}
	return strings.TrimPrefix(clean, `/`)
}
