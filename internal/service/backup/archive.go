// archive.go 备份包 tar.gz 打包 / 解包（流式、支持排除规则）。
//
// 打包统一「目录整体入包、保留顶层目录名」；解包前做路径穿越校验：
// 条目名与符号链接目标都必须在目标目录之内（判定收在 pathguard 里）。
package backup

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

// tarGzDir 把目录打包为 tar.gz（条目相对 srcDir 平铺，解包即还原为该目录内容；
// excludes 为段名匹配的相对路径前缀）。返回生成的文件路径。
func tarGzDir(srcDir, dstFile string, excludes ...string) (string, error) {
	root := filepath.Clean(srcDir)
	if err := os.MkdirAll(filepath.Dir(dstFile), 0o750); err != nil {
		return ``, err
	}
	out, err := os.OpenFile(dstFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- 路径由备份根目录约束生成
	if err != nil {
		return ``, err
	}
	_ = out.Chmod(0o600)
	defer func() { _ = out.Close() }() // #nosec G307 -- 关闭失败通过后续 Sync/错误返回体现
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return relErr
		}
		if strings.Compare(rel, `.`) == 0 {
			return nil
		}
		if excludedRel(rel, excludes) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		return appendTarEntry(tw, p, d, rel)
	})
	if err != nil {
		return ``, err
	}
	if err = tw.Close(); err != nil {
		return ``, err
	}
	if err = gz.Close(); err != nil {
		return ``, err
	}
	return dstFile, out.Close()
}

// excludedRel 判断相对路径是否命中排除规则（前缀段匹配）。
func excludedRel(rel string, excludes []string) bool {
	for _, ex := range excludes {
		if strings.Compare(ex, ``) == 0 {
			continue
		}
		if strings.Compare(rel, ex) == 0 || strings.HasPrefix(rel, ex+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// appendTarEntry 写入单个 tar 条目。
func appendTarEntry(tw *tar.Writer, p string, d os.DirEntry, rel string) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	hdr, err := tar.FileInfoHeader(info, ``)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(rel)
	hdr.Uid, hdr.Gid = 0, 0
	if info.Mode()&os.ModeSymlink != 0 {
		if link, linkErr := os.Readlink(p); linkErr == nil {
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = link
			return tw.WriteHeader(hdr)
		}
	}
	if err = tw.WriteHeader(hdr); err != nil {
		return err
	}
	if d.IsDir() {
		return nil
	}
	src, err := os.Open(p) // #nosec G304 -- WalkDir 展开的受控路径
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // #nosec G307 -- 读文件，关闭失败不影响归档正确性
	_, err = io.Copy(tw, src)
	return err
}

// 解包防护上限：总量与条目数双限制，防止 gzip/tar 炸弹写满磁盘或耗尽 inode。
const (
	maxBackupExtractBytes   = int64(8) << 30
	maxBackupExtractEntries = 200000
)

// untarGz 解包 tar.gz 到 dstDir。
// 路径安全交给 pathguard：条目名走 EntryPath（绝对路径 / .. / 反斜杠逃逸一律拒绝），
// 符号链接条目走 LinkWithin（Linkname 必须相对且落在 dstDir 内），
// 每次落盘前再按真实路径复核一次（NoSymlinkEscape），堵「先建外链再往里写」。
func untarGz(srcFile, dstDir string) error {
	in, err := os.Open(srcFile) // #nosec G304 -- 路径由备份根目录约束生成
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // #nosec G307 -- 读文件，关闭失败不影响解包正确性
	gz, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf(`备份包不是 gzip 格式: %w`, err)
	}
	defer func() { _ = gz.Close() }() // #nosec G307 -- 解压流关闭失败不阻断结果
	tr := tar.NewReader(gz)
	var totalBytes int64
	entries := 0
	for {
		hdr, next := tr.Next()
		if next != nil {
			break
		}
		entries++
		if entries > maxBackupExtractEntries {
			return fmt.Errorf(`%w: 备份包条目过多（上限 %d 个）`, ErrManifestInvalid, maxBackupExtractEntries)
		}
		if hdr.Size < 0 {
			return fmt.Errorf(`%w: 条目 %s 大小非法`, ErrManifestInvalid, hdr.Name)
		}
		if hdr.Typeflag == tar.TypeReg {
			if hdr.Size > maxBackupExtractBytes-totalBytes {
				return fmt.Errorf(`%w: 解压内容超过上限（%d GB）`, ErrManifestInvalid, maxBackupExtractBytes>>30)
			}
		}
		target, err := pathguard.EntryPath(dstDir, hdr.Name)
		if err != nil {
			return fmt.Errorf(`%w: %s`, ErrManifestInvalid, err)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			if err = pathguard.LinkWithin(dstDir, target, hdr.Linkname); err != nil {
				return fmt.Errorf(`%w: %s`, ErrManifestInvalid, err)
			}
		}
		if err = pathguard.NoSymlinkEscape(dstDir, target); err != nil {
			return fmt.Errorf(`%w: %s`, ErrManifestInvalid, err)
		}
		if err = extractEntry(hdr, tr, target); err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg {
			totalBytes += hdr.Size
		}
	}
	return nil
}

// extractEntry 还原单个 tar 条目（目录 / 符号链接 / 普通文件）。
func extractEntry(hdr *tar.Header, r io.Reader, target string) error {
	switch hdr.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0o750)
	case tar.TypeSymlink:
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		_ = os.Remove(target)
		return os.Symlink(hdr.Linkname, target)
	case tar.TypeReg:
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		mode := os.FileMode(hdr.Mode & 0o777)
		// 备份包来自历史归档，可能含 group/other 可写位；还原时收紧，
		// 避免把 0666/0777 的敏感文件权限带回宿主机。
		mode &^= 0o022
		if mode == 0 {
			mode = 0o600
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY,
			mode) // #nosec G304 -- 已做穿越校验的目标路径
		if err != nil {
			return err
		}
		if _, err = io.Copy(out, io.LimitReader(r, hdr.Size+1)); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	default:
		return nil // 硬链接等类型跳过（面板场景不涉及）
	}
}

// tarGzEntries 打包 parent 下的指定条目（文件 / 目录均可）到 dstFile。
func tarGzEntries(parent string, entries []string, dstFile string) error {
	if err := os.MkdirAll(filepath.Dir(dstFile), 0o750); err != nil {
		return err
	}
	out, err := os.OpenFile(dstFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- 路径由备份根目录约束生成
	if err != nil {
		return err
	}
	_ = out.Chmod(0o600)
	defer func() { _ = out.Close() }() // #nosec G307 -- 关闭失败通过后续错误返回体现
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, name := range entries {
		full := filepath.Join(parent, name)
		d, err := os.Stat(full)
		if err != nil {
			return err
		}
		if err = appendTarEntry(tw, full, &entryInfo{full: full, info: d}, filepath.ToSlash(name)); err != nil {
			return err
		}
	}
	if err = tw.Close(); err != nil {
		return err
	}
	if err = gz.Close(); err != nil {
		return err
	}
	return out.Close()
}
