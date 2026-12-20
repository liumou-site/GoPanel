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
	"path"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// maxExtractBytes 单次解压的总字节上限（默认 8GB，防止解压炸弹写满磁盘）。
const maxExtractBytes = int64(8) << 30

// maxExtractEntries 单次解压的条目数上限：总量上限挡不住「几百万个空文件」
// 这类 inode 炸弹（占用的是目录项而不是字节），单独加一条条目数限制。
const maxExtractEntries = 200000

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
	if len(zr.File) > maxExtractEntries {
		return fmt.Errorf(`归档条目过多（上限 %d 个）`, maxExtractEntries)
	}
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
		remaining := maxExtractBytes - total
		if remaining <= 0 {
			return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
		}
		written, err := writeZipEntry(file, dest, remaining)
		if err != nil {
			return err
		}
		total += written
		if total > maxExtractBytes {
			return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
		}
	}
	return nil
}

// writeZipEntry 写出单个 zip 条目（自动创建父目录），并返回实际写出的字节数。
// remaining 为本次允许写入的最大字节数：以实际解压流计数，不信任 ZIP 头声明大小。
func writeZipEntry(file *zip.File, dest string, remaining int64) (int64, error) {
	if remaining <= 0 {
		return 0, fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return 0, err
	}
	rc, err := file.Open()
	if err != nil {
		return 0, err
	}
	defer func() { _ = rc.Close() }()
	// #nosec G304 -- 目标路径已经过 Resolve 白名单校验，且在 destRoot 之内
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode().Perm()|0o600)
	if err != nil {
		return 0, err
	}
	written, copyErr := copyLimited(out, rc, remaining)
	if copyErr != nil {
		_ = out.Close()
		_ = os.Remove(dest)
		return written, copyErr
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dest)
		return written, err
	}
	return written, nil
}

// copyLimited 按实际读取字节限制写入量，超过 remaining 立即报错（不依赖归档头声明）。
func copyLimited(dst io.Writer, src io.Reader, remaining int64) (int64, error) {
	written, err := io.Copy(dst, io.LimitReader(src, remaining+1))
	if err != nil {
		return written, err
	}
	if written > remaining {
		return written, fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
	}
	return written, nil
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
	return untarStream(reader, targetAbs)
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

// untarStream 逐条解压 tar 数据。
//
// 直接把解压后的流交给 tar.Reader（不经 []byte 中转）：既避免整包读进内存
// （解压炸弹 / 大归档下相当于「解压后体积 × 2」的峰值），也避免
// `string(data)` 复制把非 UTF-8 的二进制内容改写成 EF BF BD，导致解压出来的
// 文件与原始归档逐字节不一致。
func untarStream(reader io.Reader, targetAbs string) error {
	tr := tar.NewReader(reader)
	var total int64
	entries := 0
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		entries++
		if entries > maxExtractEntries {
			return fmt.Errorf(`归档条目过多（上限 %d 个）`, maxExtractEntries)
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
			remaining := maxExtractBytes - total
			if remaining <= 0 {
				return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
			}
			if err := checkProtectedWrite(dest); err != nil {
				return err
			}
			written, err := writeTarEntry(tr, dest, os.FileMode(util.ToUint32(int64(header.Mode))), remaining)
			if err != nil {
				return err
			}
			total += written
			if total > maxExtractBytes {
				return fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
			}
		default:
			continue // 设备节点 / FIFO 等不落盘
		}
	}
}

// writeTarEntry 写出单个 tar 普通文件条目，返回实际写入字节数。
func writeTarEntry(tr *tar.Reader, dest string, mode os.FileMode, remaining int64) (int64, error) {
	if remaining <= 0 {
		return 0, fmt.Errorf(`解压内容超过上限（%d GB）`, maxExtractBytes>>30)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return 0, err
	}
	// #nosec G304 -- 解压目标已经过 safeExtractTarget 校验，未越出根目录
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return 0, err
	}
	written, copyErr := copyLimited(out, tr, remaining)
	if copyErr != nil {
		_ = out.Close()
		_ = os.Remove(dest)
		return written, copyErr
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dest)
		return written, err
	}
	return written, nil
}

// safeExtractPath 计算解压目标路径，拒绝越界（zip-slip）与绝对路径条目。
func safeExtractPath(targetAbs, entryName string) (string, error) {
	// 统一成 POSIX 分隔符再判定：归档内条目名按规范是 `/`，但 Windows 打的包
	// 可能用 `\`。这里必须直接换字符，不能用 filepath.ToSlash —— 后者在 Unix
	// 上原样返回，`..\..\etc` 就混过了下面的逃逸检查。
	entryName = strings.ReplaceAll(entryName, `\`, `/`)
	name := trimArchiveName(entryName)
	if strings.Compare(name, ``) == 0 {
		return ``, fmt.Errorf(`归档内存在空条目名`)
	}
	if strings.HasPrefix(name, `/`) || strings.Contains(name, `:`) {
		return ``, fmt.Errorf(`归档条目 %s 包含绝对路径，已拒绝解压`, entryName)
	}
	cleaned := path.Clean(name)
	if strings.Compare(cleaned, `..`) == 0 || strings.HasPrefix(cleaned, `../`) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录，已拒绝解压`, entryName)
	}
	dest := filepath.Join(targetAbs, filepath.FromSlash(cleaned))
	target := filepath.Clean(targetAbs)
	if strings.Compare(dest, target) != 0 && !strings.HasPrefix(dest, target+string(filepath.Separator)) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录，已拒绝解压`, entryName)
	}
	// 真实路径复核：目标目录内若已存在指向外部的符号链接，必须拒绝写入。
	if err := pathguard.NoSymlinkEscape(target, dest); err != nil {
		return ``, fmt.Errorf(`归档条目 %s 路径不安全: %v`, entryName, err)
	}
	return dest, nil
}
