// zip_download.go 打包下载：把多个已解析路径（文件或目录，递归）写入 ZIP 流。
// 编排与递归打包属文件域业务逻辑，handler 只负责响应头与流对接。
package file

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WriteArchive 把已解析路径列表写入 ZIP 流（目录递归；entryName 用相对路径）。
// 条目级错误（单个文件读取失败）不中断整包：跳过并记录，全部失败时返回错误，
// 避免「一个坏文件导致整个下载中断」。
func (s *Service) WriteArchive(w io.Writer, items []Resolved) error {
	zw := zip.NewWriter(w)
	defer func() { _ = zw.Close() }()
	var skipped []string
	for _, item := range items {
		if err := s.addToZip(zw, item.Abs, item.Rel); err != nil {
			skipped = append(skipped, fmt.Sprintf(`%s: %v`, item.Rel, err))
		}
	}
	if len(skipped) == len(items) && len(items) > 0 {
		return fmt.Errorf(`打包失败: %s`, skipped[0])
	}
	return nil
}

// addToZip 把单个路径（文件或目录，递归）写入 ZIP。
func (s *Service) addToZip(zw *zip.Writer, abs, entryName string) error {
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(entryName)
	if info.IsDir() {
		header.Name += `/`
		if _, err := zw.CreateHeader(header); err != nil {
			return err
		}
		items, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		for _, child := range items {
			if err := s.addToZip(zw, filepath.Join(abs, child.Name()), entryName+`/`+child.Name()); err != nil {
				return err
			}
		}
		return nil
	}
	header.Method = zip.Deflate
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	// #nosec G304 -- 路径已经过 Resolve 白名单校验
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(writer, f)
	return err
}
