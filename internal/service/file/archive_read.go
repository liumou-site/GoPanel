// archive_read.go 归档解压：zip / tar / tar.gz / tar.bz2 / tar.xz。
//
// 安全约定（对齐 1Panel / os.Archive 的加固做法）：
//   - 条目名先 Clean，禁止 ../ 逃逸到目标目录之外（zip-slip）；
//   - 拒绝绝对路径与 Windows 盘符形式的条目名；
//   - 符号链接条目跳过，避免解压后被指向目标目录之外。
package file

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/file"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// maxExtractBytes 单次解压的总字节上限（默认 8GB，防止解压炸弹写满磁盘）。
const maxExtractBytes = int64(8) << 30

// readArchive 按格式解压到目标目录。
func readArchive(format, archiveAbs, targetAbs string) error {
	if err := os.MkdirAll(targetAbs, 0o750); err != nil {
		return err
	}
	switch filedata.NormalizeArchive(format) {
	case filedata.ArchiveZip:
		return readZipArchive(archiveAbs, targetAbs)
	default:
		return readTarArchive(format, archiveAbs, targetAbs)
	}
}

// readZipArchive 解压 zip 归档。
func readZipArchive(archiveAbs, targetAbs string) error {
	zr, err := zip.OpenReader(archiveAbs)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	var total int64
	for _, file := range zr.File {
		dest, err := safeExtractPath(targetAbs, file.Name)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, file.Mode().Perm()|0o700); err != nil {
				return err
			}
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			continue // 跳过符号链接条目
		}
		if err := checkProtectedWrite(dest); err != nil {
			return err
		}
		total += util.ToInt64FromUint64(file.UncompressedSize64)
		if total > maxExtractBytes {
			return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
		}
		if err := writeZipEntry(file, dest); err != nil {
			return err
		}
	}
	return nil
}

// writeZipEntry 写出单个 zip 条目（自动创建父目录）。
func writeZipEntry(file *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	// #nosec G304 -- 目标路径已经过 Resolve 白名单校验，且在 destRoot 之内
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	// #nosec G110 -- 解压总量已在调用方按 maxExtractBytes（默认 8GB）逐条累计拦截，
	// 这里的 Copy 不会无限写入；gosec 看不到跨函数的累计校验。
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// readTarArchive 解压 tar 归档（可带 gzip / bzip2 / xz 外层压缩）。
func readTarArchive(format, archiveAbs, targetAbs string) error {
	// #nosec G304 -- 归档路径已经过 Resolve 白名单校验
	f, err := os.Open(archiveAbs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	reader, closer := tarReadLayers(f, format)
	defer closer()
	ba, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	return untarBytes(ba, targetAbs)
}

// tarReadLayers 按格式包装外层解压器。
func tarReadLayers(f *os.File, format string) (io.Reader, func()) {
	noop := func() {}
	switch filedata.NormalizeArchive(format) {
	case filedata.ArchiveGz:
		gr, err := gzip.NewReader(f)
		if err != nil {
			return errReader{err: err}, noop
		}
		return gr, func() { _ = gr.Close() }
	case filedata.ArchiveBz2:
		return bzip2Reader(f), noop
	case filedata.ArchiveXz:
		// 标准库无 xz：走纯 Go 实现的 lzma 读取器
		r, closer, err := newXZReader(f)
		if err != nil {
			return errReader{err: err}, noop
		}
		return r, closer
	default:
		return f, noop
	}
}

// errReader 把构造期错误延后到读取时抛出（保持返回签名简洁）。
type errReader struct {
	err error // 构造期产生的错误，读取时返回
}

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// untarBytes 逐条解压 tar 数据。
func untarBytes(data []byte, targetAbs string) error {
	tr := tar.NewReader(strings.NewReader(string(data)))
	var total int64
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		dest, err := safeExtractPath(targetAbs, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, os.FileMode(util.ToUint32(int64(header.Mode)))|0o700); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			continue // 跳过链接条目
		case tar.TypeReg:
			total += header.Size
			if total > maxExtractBytes {
				return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
			}
			if err := checkProtectedWrite(dest); err != nil {
				return err
			}
			if err := writeTarEntry(tr, dest, os.FileMode(util.ToUint32(int64(header.Mode)))); err != nil {
				return err
			}
		default:
			continue // 设备节点 / FIFO 等不落盘
		}
	}
}

// writeTarEntry 写出单个 tar 普通文件条目。
func writeTarEntry(tr *tar.Reader, dest string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	// #nosec G304 -- 解压目标已经过 safeExtractTarget 校验，未越出根目录
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, tr); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// safeExtractPath 计算解压目标路径，拒绝越界（zip-slip）与绝对路径条目。
func safeExtractPath(targetAbs, entryName string) (string, error) {
	name := trimArchiveName(entryName)
	if name == `` {
		return ``, fmt.Errorf(`归档内存在空条目名`)
	}
	if filepath.IsAbs(filepath.FromSlash(name)) || strings.Contains(name, `:`) {
		return ``, fmt.Errorf(`归档条目 %s 包含绝对路径，已拒绝解压`, entryName)
	}
	cleaned := filepath.Clean(filepath.FromSlash(name))
	if cleaned == `..` || strings.HasPrefix(cleaned, `..`+string(filepath.Separator)) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录，已拒绝解压`, entryName)
	}
	dest := filepath.Join(targetAbs, cleaned)
	target := filepath.Clean(targetAbs)
	if dest != target && !strings.HasPrefix(dest, target+string(filepath.Separator)) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录，已拒绝解压`, entryName)
	}
	return dest, nil
}
