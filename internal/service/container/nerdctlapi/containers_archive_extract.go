package nerdctlapi

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// streamArchive 把临时目录中的目标打成 tar 流。根目录用 . 保留顶层条目，
// 非根目录用相对路径，使 tar 顶层名称与 Docker 归档语义一致。
type archiveStreamPaths struct {
	tmp, local, clean string
}

func streamArchive(ctx context.Context, dst io.Writer, p archiveStreamPaths) error {
	args := []string{`-C`, p.tmp, `-cf`, `-`}
	if strings.Compare(p.clean, `/`) == 0 {
		args = append(args, `.`)
	} else {
		rel, err := filepath.Rel(p.tmp, p.local)
		if err != nil {
			return err
		}
		args = append(args, rel)
	}
	// tar 是宿主机固定二进制，不是 nerdctl；不能复用 command 的全局参数。
	cmd := execTarCommand(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stdout = dst
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stderr.String())
		if strings.Compare(text, ``) == 0 {
			text = err.Error()
		}
		return fmt.Errorf(`打包容器路径失败: %s`, text)
	}
	return nil
}

func execTarCommand(ctx context.Context, args ...string) *exec.Cmd {
	// 独立函数便于测试替换 PATH；tar 只接收本包生成的临时目录与相对路径。
	// #nosec G204 G702 -- 固定宿主 tar，参数不经过 shell。
	return exec.CommandContext(ctx, `tar`, args...)
}

// extractTarToDir 安全解包 tar 到临时目录，返回顶层条目名。
func extractTarToDir(body io.Reader, root string) ([]string, error) {
	tr := tar.NewReader(body)
	top := map[string]bool{}
	var total int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf(`解析上传归档失败: %w`, err)
		}
		name := strings.TrimPrefix(strings.TrimPrefix(header.Name, `/`), `./`)
		name = path.Clean(name)
		if strings.Compare(name, `.`) == 0 || strings.Compare(name, ``) == 0 {
			continue
		}
		if name == `..` || strings.HasPrefix(name, `../`) {
			return nil, fmt.Errorf(`归档条目路径非法: %s`, header.Name)
		}
		dest := filepath.Join(root, filepath.FromSlash(name))
		if !isWithinDir(root, dest) {
			return nil, fmt.Errorf(`归档条目越界: %s`, header.Name)
		}
		if err := ensureNoSymlinkParents(root, dest); err != nil {
			return nil, err
		}
		total += header.Size
		if total > maxArchiveExtractBytes {
			return nil, fmt.Errorf(`归档解包超过 %d 字节上限`, maxArchiveExtractBytes)
		}
		if err := extractTarEntry(root, name, header, tr); err != nil {
			return nil, err
		}
		if first := strings.SplitN(filepath.ToSlash(name), `/`, 2)[0]; strings.Compare(first, ``) != 0 {
			top[first] = true
		}
	}
	names := make([]string, 0, len(top))
	for name := range top {
		names = append(names, name)
	}
	return names, nil
}

func extractTarEntry(root, name string, header *tar.Header, body io.Reader) error {
	dest := filepath.Join(root, filepath.FromSlash(name))
	switch header.Typeflag {
	case tar.TypeDir:
		mode := archiveMode(header.Mode, archiveDefaultDirMode)
		if err := os.MkdirAll(dest, mode); err != nil {
			return err
		}
		_ = os.Chmod(dest, mode)
	case tar.TypeReg, tar.TypeRegA:
		return extractRegularFile(dest, header, body)
	case tar.TypeSymlink:
		if err := os.MkdirAll(filepath.Dir(dest), archiveDefaultDirMode); err != nil {
			return err
		}
		return os.Symlink(header.Linkname, dest)
	case tar.TypeLink:
		return extractHardLink(root, dest, header.Linkname)
	default:
		// 设备、FIFO、扩展头等条目不允许写入宿主机临时目录。
		return nil
	}
	return nil
}

func extractRegularFile(dest string, header *tar.Header, body io.Reader) error {
	mode := archiveMode(header.Mode, archiveDefaultFileMode)
	if err := os.MkdirAll(filepath.Dir(dest), archiveDefaultDirMode); err != nil {
		return err
	}
	// #nosec G304 -- dest 由 extractTarToDir 校验在 root 内且父目录无软链接。
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.CopyN(f, body, header.Size)
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf(`解包文件 %s 失败: %w`, header.Name, copyErr)
	}
	if closeErr != nil {
		return closeErr
	}
	_ = os.Chmod(dest, mode)
	return nil
}

func extractHardLink(root, dest, linkName string) error {
	linkName = strings.TrimPrefix(strings.TrimPrefix(linkName, `/`), `./`)
	target := filepath.Join(root, filepath.FromSlash(linkName))
	if !isWithinDir(root, target) {
		return fmt.Errorf(`硬链接目标越界: %s`, linkName)
	}
	if err := os.MkdirAll(filepath.Dir(dest), archiveDefaultDirMode); err != nil {
		return err
	}
	return os.Link(target, dest)
}

func archiveMode(raw int64, fallback os.FileMode) os.FileMode {
	if raw < 0 || raw > 0o777 {
		return fallback
	}
	// #nosec G115 -- raw 已限制在 0..0777，转换不会溢出。
	if mode := os.FileMode(raw).Perm(); mode != 0 {
		return mode
	}
	return fallback
}

func isWithinDir(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != `..` && !strings.HasPrefix(rel, `..`+string(filepath.Separator))
}

func ensureNoSymlinkParents(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return err
	}
	parts := strings.Split(rel, string(filepath.Separator))
	for i := 1; i < len(parts); i++ {
		parent := filepath.Join(root, filepath.Join(parts[:i]...))
		info, err := os.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf(`归档条目经过软链接目录: %s`, parent)
		}
	}
	return nil
}
