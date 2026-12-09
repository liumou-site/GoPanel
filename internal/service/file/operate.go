// operate.go 文件操作：重命名 / 删除 / 复制 / 移动 / 权限修改。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// Rename 重命名文件或目录（同一目录内改名，不允许借机跨目录移动）。
func (s *Service) Rename(p filedata.TargetParams) (*filedata.TargetResult, error) {
	if err := validateName(p.Name); err != nil {
		return nil, err
	}
	rel := filedata.NormalizePath(p.Path)
	if strings.Compare(rel, ``) == 0 {
		return nil, fmt.Errorf(`根目录不能重命名`)
	}
	abs, err := s.ResolveForWrite(rel)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf(`路径不存在: %v`, err)
	}
	next := filedata.JoinPath(filedata.ParentPath(rel), strings.TrimSpace(p.Name))
	nextAbs, err := s.ResolveForWrite(next)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(nextAbs); err == nil {
		return nil, fmt.Errorf(`%s 已存在`, displayPath(next))
	}
	if err := os.Rename(abs, nextAbs); err != nil {
		return nil, fmt.Errorf(`重命名失败: %v`, err)
	}
	return &filedata.TargetResult{Path: next, Name: filepath.Base(nextAbs)}, nil
}

// Delete 批量删除文件或目录（目录递归删除）。
func (s *Service) Delete(paths []string) (*filedata.BatchResult, error) {
	out := &filedata.BatchResult{Succeeded: []string{}, Failed: []string{}}
	for _, item := range paths {
		rel := filedata.NormalizePath(item)
		if strings.Compare(rel, ``) == 0 {
			out.Failed = append(out.Failed, `/: 不允许删除根目录`)
			continue
		}
		abs, err := s.ResolveForWrite(rel)
		if err != nil {
			out.Failed = append(out.Failed, rel+`: `+err.Error())
			continue
		}
		if err := os.RemoveAll(abs); err != nil {
			out.Failed = append(out.Failed, rel+`: `+err.Error())
			continue
		}
		out.Succeeded = append(out.Succeeded, rel)
	}
	return out, nil
}

// Copy 批量复制到目标目录（Overwrite=false 时目标已存在则跳过）。
func (s *Service) Copy(p filedata.TransferParams) (*filedata.BatchResult, error) {
	return s.transfer(p, false)
}

// Move 批量移动到目标目录（跨设备时自动回退「复制 + 删除」）。
func (s *Service) Move(p filedata.TransferParams) (*filedata.BatchResult, error) {
	return s.transfer(p, true)
}

// transfer 复制 / 移动的公共实现（move=true 时移动）。
func (s *Service) transfer(p filedata.TransferParams, move bool) (*filedata.BatchResult, error) {
	targetRel := filedata.NormalizePath(p.Target)
	targetAbs, err := s.Resolve(targetRel)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(targetAbs)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf(`目标目录不存在: %s`, displayPath(targetRel))
	}
	out := &filedata.BatchResult{Succeeded: []string{}, Failed: []string{}}
	for _, item := range p.Paths {
		srcRel := filedata.NormalizePath(item)
		reason := s.transferOne(transferOneParams{
			srcRel:    srcRel,
			targetRel: targetRel,
			targetAbs: targetAbs,
			overwrite: p.Overwrite,
			move:      move,
		})
		if strings.Compare(reason, ``) == 0 {
			out.Succeeded = append(out.Succeeded, srcRel)
			continue
		}
		out.Failed = append(out.Failed, srcRel+`: `+reason)
	}
	return out, nil
}

// transferOneParams 单条目复制 / 移动的传参（函数之间调用使用）。
type transferOneParams struct {
	// srcRel 源相对路径
	srcRel string
	// targetRel 目标目录相对路径
	targetRel string
	// targetAbs 目标目录绝对路径
	targetAbs string
	// overwrite 目标已存在时是否覆盖
	overwrite bool
	// move true = 移动，false = 复制
	move bool
}

// transferOne 处理单个条目，返回空串表示成功。
func (s *Service) transferOne(p transferOneParams) string {
	if strings.Compare(p.srcRel, ``) == 0 {
		return `不允许操作根目录`
	}
	if strings.Compare(p.srcRel, p.targetRel) == 0 {
		return `源与目标相同`
	}
	// 禁止把目录移动到自身子目录（会造成无限递归）
	if strings.HasPrefix(p.targetRel, p.srcRel+`/`) {
		return `不能移动或复制到自身的子目录`
	}
	srcAbs, err := s.Resolve(p.srcRel)
	if err != nil {
		return err.Error()
	}
	if p.move {
		if reason := protectedWriteReason(srcAbs); strings.Compare(reason, ``) != 0 {
			return reason
		}
	}
	if _, err := os.Stat(srcAbs); err != nil {
		return `源路径不存在`
	}
	dstAbs := filepath.Join(p.targetAbs, filepath.Base(srcAbs))
	// 覆盖写 / 移动落点命中配置文件（或其所在目录）时拦截
	if reason := protectedWriteReason(dstAbs); strings.Compare(reason, ``) != 0 {
		return reason
	}
	if _, err := os.Stat(dstAbs); err == nil {
		if !p.overwrite {
			return `目标已存在（未勾选覆盖）`
		}
		if err := os.RemoveAll(dstAbs); err != nil {
			return err.Error()
		}
	}
	if !p.move {
		return copyTree(srcAbs, dstAbs)
	}
	if err := os.Rename(srcAbs, dstAbs); err == nil {
		return ``
	}
	// 跨设备（EXDEV）回退：复制成功后删除源
	if reason := copyTree(srcAbs, dstAbs); strings.Compare(reason, ``) != 0 {
		return reason
	}
	if err := os.RemoveAll(srcAbs); err != nil {
		return `已复制但源删除失败: ` + err.Error()
	}
	return ``
}
