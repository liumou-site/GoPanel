// archive_write.go 归档写出：zip / tar / tar.gz / tar.bz2 / tar.xz。
package file

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/file"
)

// writeArchive 按格式写出归档文件。
func writeArchive(format, archiveAbs string, sources []archiveSource) error {
	// #nosec G304 -- 归档路径已经过 Resolve 白名单校验
	out, err := os.OpenFile(archiveAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	switch filedata.NormalizeArchive(format) {
	case filedata.ArchiveZip:
		return writeZip(out, sources)
	default:
		return writeTar(out, format, sources)
	}
}

// writeZip 写出 zip 归档（保留 Unix 权限位与目录项）。
func writeZip(out io.Writer, sources []archiveSource) error {
	zw := zip.NewWriter(out)
	for _, src := range sources {
		if err := addZipEntry(zw, src.Abs, src.Name); err != nil {
			_ = zw.Close()
			return err
		}
	}
	return zw.Close()
}

// addZipEntry 把单个文件 / 目录（递归）写入 zip。
func addZipEntry(zw *zip.Writer, abs, entryName string) error {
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
		for _, item := range items {
			if err := addZipEntry(zw, filepath.Join(abs, item.Name()), entryName+`/`+item.Name()); err != nil {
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
	// #nosec G304 -- 源路径已经过 Resolve 白名单校验
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(writer, f)
	return err
}

// writeTar 写出 tar 归档（可选 gzip / bzip2 / xz 外层压缩）。
func writeTar(out io.Writer, format string, sources []archiveSource) error {
	writer, closer, err := tarLayers(out, format)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(writer)
	for _, src := range sources {
		if err := addTarEntry(tw, src.Abs, src.Name); err != nil {
			_ = tw.Close()
			_ = closer()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = closer()
		return err
	}
	return closer()
}

// tarLayers 按格式包装外层压缩器，返回写入目标与收尾函数。
func tarLayers(out io.Writer, format string) (io.Writer, func() error, error) {
	noop := func() error { return nil }
	switch filedata.NormalizeArchive(format) {
	case filedata.ArchiveGz:
		gz := gzip.NewWriter(out)
		return gz, gz.Close, nil
	case filedata.ArchiveBz2, filedata.ArchiveXz:
		return nil, noop, errUnsupportedWriteFormat(filedata.NormalizeArchive(format))
	default:
		return out, noop, nil
	}
}

// errUnsupportedWriteFormat 写出侧不支持的外层压缩格式（读侧仍支持）。
func errUnsupportedWriteFormat(format string) error {
	return &unsupportedFormatError{format: format}
}

// unsupportedFormatError 不支持的写出格式错误。
type unsupportedFormatError struct {
	format string // 不支持的压缩格式名
}

func (e *unsupportedFormatError) Error() string {
	return `压缩格式 ` + e.format + ` 暂不支持新建（解压可用），请选择 zip / tar / tar.gz`
}

// addTarEntry 把单个文件 / 目录（递归）写入 tar。
func addTarEntry(tw *tar.Writer, abs, entryName string) error {
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	name := filepath.ToSlash(entryName)
	if info.IsDir() {
		name += `/`
	}
	header, err := tar.FileInfoHeader(info, ``)
	if err != nil {
		return err
	}
	header.Name = name
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	if info.IsDir() {
		items, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := addTarEntry(tw, filepath.Join(abs, item.Name()), entryName+`/`+item.Name()); err != nil {
				return err
			}
		}
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(abs)
		if err != nil {
			return err
		}
		header.Linkname = link
		return tw.WriteHeader(header)
	}
	// #nosec G304 -- 源路径已经过 Resolve 白名单校验
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(tw, f)
	return err
}

// bzip2Reader 包一层 bzip2 解压（写出侧不支持，读侧使用）。
func bzip2Reader(r io.Reader) io.Reader { return bzip2.NewReader(r) }

// trimArchiveName 去掉归档内条目的前导 ./ 与 /。
func trimArchiveName(name string) string {
	name = strings.TrimPrefix(filepath.ToSlash(name), `./`)
	return strings.TrimPrefix(name, `/`)
}
