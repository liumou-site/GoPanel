// image_build_context.go 镜像构建上下文的 tar 打包与边界校验。
package container

import (
	"archive/tar"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// writeBuildContextTar 把目录打成未压缩 tar 临时文件。
// 只接受普通文件、目录和指向上下文内部的符号链接，跳过 socket / 设备 /
// FIFO，防止构建上下文把系统特殊文件打包进去。
func writeBuildContextTar(root, dockerfile string) (path string, total int64, files int, err error) {
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return ``, 0, 0, fmt.Errorf(`解析构建上下文失败: %w`, err)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return ``, 0, 0, err
	}
	root = abs

	dockerfilePath := filepath.Join(root, filepath.FromSlash(dockerfile))
	if info, statErr := os.Stat(dockerfilePath); statErr != nil || !info.Mode().IsRegular() {
		return ``, 0, 0, fmt.Errorf(`Dockerfile 不存在或不是普通文件: %s`, dockerfile)
	}

	tmp, err := os.CreateTemp(``, `gopanel-build-*.tar`)
	if err != nil {
		return ``, 0, 0, fmt.Errorf(`创建构建上下文临时文件失败: %w`, err)
	}
	path = tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = tmp.Close()
			_ = os.Remove(path)
		}
	}()

	// 用 os.Root 把读取范围钉在上下文根目录内，避免 WalkDir 回调里
	// 路径被替换成指向外部的符号链接（TOCTOU）。
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		_ = tmp.Close()
		return ``, 0, 0, fmt.Errorf(`打开构建上下文失败: %w`, err)
	}
	defer func() { _ = rootFS.Close() }()

	tw := tar.NewWriter(tmp)
	walkErr := filepath.WalkDir(root, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if current == root {
			return nil
		}
		if files > maxBuildContextFiles {
			return fmt.Errorf(`构建上下文文件数超过上限 %d`, maxBuildContextFiles)
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()
		if mode&os.ModeSocket != 0 || mode&os.ModeDevice != 0 || mode&os.ModeNamedPipe != 0 || mode&os.ModeCharDevice != 0 {
			return nil
		}
		var link string
		if mode&os.ModeSymlink != 0 {
			target, err := os.Readlink(current)
			if err != nil {
				return err
			}
			if filepath.IsAbs(target) {
				return fmt.Errorf(`构建上下文包含绝对符号链接，已拒绝: %s -> %s`, name, target)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(current), target))
			if relToRoot, relErr := filepath.Rel(root, resolved); relErr != nil || relToRoot == `..` || strings.HasPrefix(relToRoot, `..`+string(filepath.Separator)) {
				return fmt.Errorf(`构建上下文符号链接指向外部，已拒绝: %s -> %s`, name, target)
			}
			link = target
			info = &symlinkInfo{FileInfo: info, size: 0}
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		header.Name = name
		header.Mode = int64(mode.Perm())
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		files++
		if mode.IsRegular() {
			src, err := rootFS.Open(rel)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(tw, io.LimitReader(src, maxBuildContextBytes-total+1))
			_ = src.Close()
			if copyErr != nil {
				return copyErr
			}
			total += n
			if total > maxBuildContextBytes {
				return fmt.Errorf(`构建上下文超过上限 %s`, humanBytes(maxBuildContextBytes))
			}
		}
		return nil
	})
	if walkErr != nil {
		_ = tw.Close()
		return ``, 0, 0, walkErr
	}
	if err := tw.Close(); err != nil {
		return ``, 0, 0, fmt.Errorf(`结束打包失败: %w`, err)
	}
	if err := tmp.Close(); err != nil {
		return ``, 0, 0, err
	}
	success = true
	return path, total, files, nil
}

// symlinkInfo 让符号链接文件头大小归零，避免 tar 读取链接目标字节。
type symlinkInfo struct {
	os.FileInfo
	size int64
}

func (s *symlinkInfo) Size() int64 { return s.size }
