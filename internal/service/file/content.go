// content.go 文本文件内容读写（在线编辑）。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// maxWriteBytes 单次保存的文本上限（4MB），防止误把大文件写进请求体。
const maxWriteBytes = 4 << 20

// Read 读取文本文件内容（超限截断，二进制文件拒绝）。
func (s *Service) Read(p filedata.ReadParams) (*filedata.FileContentView, error) {
	abs, err := s.Resolve(p.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf(`文件不存在: %v`, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf(`%s 是目录，不是文件`, displayPath(p.Path))
	}
	if !isTextFile(abs, info.Size()) {
		return nil, fmt.Errorf(`二进制文件不支持在线预览与编辑`)
	}
	limit := p.MaxBytes
	if limit <= 0 {
		limit = defaultTextMaxBytes
	}
	// #nosec G304 -- 路径已经过 Resolve 白名单校验
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf(`读取文件失败: %v`, err)
	}
	truncated := false
	if int64(len(data)) > limit {
		data = data[:limit]
		truncated = true
	}
	rel := filedata.NormalizePath(p.Path)
	return &filedata.FileContentView{
		Path:      rel,
		AbsPath:   abs,
		Name:      filepath.Base(abs),
		Size:      info.Size(),
		ModTime:   info.ModTime(),
		Content:   string(data),
		Truncated: truncated,
		Encoding:  `utf-8`,
	}, nil
}

// Write 保存文本文件内容（文件不存在时创建，父目录需存在）。
func (s *Service) Write(p filedata.WriteParams) (*filedata.TargetResult, error) {
	abs, err := s.ResolveForWrite(p.Path)
	if err != nil {
		return nil, err
	}
	if strings.Compare(filedata.NormalizePath(p.Path), ``) == 0 {
		return nil, fmt.Errorf(`请指定文件名`)
	}
	if existing, statErr := os.Stat(abs); statErr == nil && existing.IsDir() {
		return nil, fmt.Errorf(`%s 是目录，不能写入文件内容`, displayPath(p.Path))
	}
	if len(p.Content) > maxWriteBytes {
		return nil, fmt.Errorf(`内容过大（上限 %d MB）`, maxWriteBytes>>20)
	}
	if _, err := os.Stat(filepath.Dir(abs)); err != nil {
		return nil, fmt.Errorf(`上级目录不存在: %v`, err)
	}
	if err := os.WriteFile(abs, []byte(p.Content), 0o600); err != nil {
		return nil, fmt.Errorf(`写入文件失败: %v`, err)
	}
	return &filedata.TargetResult{Path: filedata.NormalizePath(p.Path), Name: filepath.Base(abs)}, nil
}

// Mkdir 新建目录（父目录必须已存在）。
func (s *Service) Mkdir(rel string) (*filedata.TargetResult, error) {
	abs, err := s.ResolveForWrite(rel)
	if err != nil {
		return nil, err
	}
	clean := filedata.NormalizePath(rel)
	if strings.Compare(clean, ``) == 0 {
		return nil, fmt.Errorf(`请指定目录名`)
	}
	if _, err := os.Stat(abs); err == nil {
		return nil, fmt.Errorf(`%s 已存在`, displayPath(clean))
	}
	if _, err := os.Stat(filepath.Dir(abs)); err != nil {
		return nil, fmt.Errorf(`上级目录不存在: %v`, err)
	}
	if err := os.Mkdir(abs, 0o750); err != nil {
		return nil, fmt.Errorf(`创建目录失败: %v`, err)
	}
	return &filedata.TargetResult{Path: clean, Name: filepath.Base(abs)}, nil
}

// Create 新建空文件（内容为空，已存在时报错）。
func (s *Service) Create(rel string) (*filedata.TargetResult, error) {
	abs, err := s.ResolveForWrite(rel)
	if err != nil {
		return nil, err
	}
	clean := filedata.NormalizePath(rel)
	if strings.Compare(clean, ``) == 0 {
		return nil, fmt.Errorf(`请指定文件名`)
	}
	if _, err := os.Stat(abs); err == nil {
		return nil, fmt.Errorf(`%s 已存在`, displayPath(clean))
	}
	// #nosec G304 -- 路径已经过 ResolveForWrite 白名单与写保护校验
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf(`创建文件失败: %v`, err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf(`创建文件失败: %v`, err)
	}
	return &filedata.TargetResult{Path: clean, Name: filepath.Base(abs)}, nil
}

// validateName 校验重命名目标名（禁止路径分隔与相对路径逃逸）。
func validateName(name string) error {
	trimmed := strings.TrimSpace(name)
	switch {
	case strings.Compare(trimmed, ``) == 0:
		return fmt.Errorf(`名称不能为空`)
	case strings.Compare(trimmed, `.`) == 0 || strings.Compare(trimmed, `..`) == 0:
		return fmt.Errorf(`非法名称`)
	case strings.ContainsAny(trimmed, `/\`):
		return fmt.Errorf(`名称中不能包含路径分隔符`)
	}
	return nil
}
