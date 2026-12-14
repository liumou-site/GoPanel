// container_files.go 容器文件浏览、下载与上传（Docker 兼容引擎）。
//
// 全部走 Engine 的 archive 接口（CopyFromContainer / CopyToContainer），
// 不依赖容器内有 tar / shell；停止的容器同样可读写。
// 目录列表从 tar 头部解析，只返回当前层条目；下载流式返回，上传限制大小。
package container

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/moby/moby/client"
)

const (
	// containerFileTimeout 单次文件操作超时（大文件下载可能较慢）。
	containerFileTimeout = 10 * time.Minute
	// maxContainerFileSize 上传 / 下载单文件上限。
	maxContainerFileSize int64 = 256 << 20
)

// ContainerFileDownload 下载流；调用方负责 Close。
type ContainerFileDownload struct {
	Name   string
	Size   int64
	Reader io.ReadCloser
}

// ListContainerFiles 列出容器内目录；path 为空时从根目录开始。
func (s *Service) ListContainerFiles(containerID, targetPath, endpoint string) (*containerdata.ContainerFileList, error) {
	cleanPath, err := normalizeContainerPath(targetPath)
	if err != nil {
		return nil, err
	}
	cli, err := s.fileEngine(endpoint)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), containerFileTimeout)
	defer cancel()

	result, err := cli.CopyFromContainer(ctx, containerID, client.CopyFromContainerOptions{SourcePath: cleanPath})
	if err != nil {
		return nil, fmt.Errorf(`读取容器目录失败: %w`, err)
	}
	defer func() { _ = result.Content.Close() }()
	stat := result.Stat

	// 文件路径直接返回单条，不解析 tar。
	if !stat.Mode.IsDir() {
		return &containerdata.ContainerFileList{
			Path: cleanPath,
			Entries: []containerdata.ContainerFileEntry{{
				Name:       path.Base(cleanPath),
				Path:       cleanPath,
				IsDir:      false,
				Size:       stat.Size,
				Mode:       fmt.Sprintf(`%04o`, stat.Mode.Perm()),
				ModTime:    stat.Mtime.Unix(),
				LinkTarget: stat.LinkTarget,
			}},
		}, nil
	}

	base := path.Base(strings.TrimSuffix(cleanPath, `/`))
	if cleanPath == `/` {
		base = ``
	}
	entries := make([]containerdata.ContainerFileEntry, 0, 64)
	seen := map[string]bool{}
	reader := tar.NewReader(result.Content)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// 部分引擎在目录归档末尾返回非标准 EOF；已解析的条目仍然可用。
			if len(entries) > 0 {
				break
			}
			return nil, fmt.Errorf(`解析目录归档失败: %w`, err)
		}
		name := strings.TrimPrefix(strings.TrimPrefix(header.Name, `./`), `/`)
		name = strings.TrimSuffix(name, `/`)
		if name == `` || name == base {
			continue
		}
		rel := name
		if base != `` {
			if strings.HasPrefix(name, base+`/`) {
				rel = strings.TrimPrefix(name, base+`/`)
			} else if strings.Contains(name, `/`) && base != `` {
				// 有些引擎返回完整绝对路径（去掉前导 / 后仍含当前目录）。
				if idx := strings.LastIndex(name, `/`+base+`/`); idx >= 0 {
					rel = name[idx+len(base)+2:]
				} else {
					continue
				}
			}
		}
		if rel == `` || strings.Contains(rel, `/`) {
			continue
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		isDir := header.Typeflag == tar.TypeDir
		entry := containerdata.ContainerFileEntry{
			Name:    rel,
			Path:    path.Join(cleanPath, rel),
			IsDir:   isDir,
			Size:    header.Size,
			Mode:    fmt.Sprintf(`%04o`, header.Mode),
			ModTime: header.ModTime.Unix(),
		}
		if header.Typeflag == tar.TypeSymlink {
			entry.LinkTarget = header.Linkname
		}
		if header.Typeflag == tar.TypeLink {
			entry.LinkTarget = header.Linkname
		}
		entries = append(entries, entry)
	}
	return &containerdata.ContainerFileList{Path: cleanPath, Entries: entries}, nil
}

// OpenContainerFile 打开容器内单个文件用于流式下载。
func (s *Service) OpenContainerFile(containerID, targetPath, endpoint string) (*ContainerFileDownload, error) {
	cleanPath, err := normalizeContainerPath(targetPath)
	if err != nil {
		return nil, err
	}
	cli, err := s.fileEngine(endpoint)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), containerFileTimeout)
	defer cancel()

	stat, err := cli.ContainerStatPath(ctx, containerID, client.ContainerStatPathOptions{Path: cleanPath})
	if err != nil {
		return nil, fmt.Errorf(`读取容器文件信息失败: %w`, err)
	}
	if stat.Stat.Mode.IsDir() {
		return nil, errors.New(`目标是目录，不能直接下载；请先进入目录选择文件`)
	}
	if stat.Stat.Size > maxContainerFileSize {
		return nil, fmt.Errorf(`文件超过下载上限 %s`, humanBytes(maxContainerFileSize))
	}
	result, err := cli.CopyFromContainer(ctx, containerID, client.CopyFromContainerOptions{SourcePath: cleanPath})
	if err != nil {
		return nil, fmt.Errorf(`读取容器文件失败: %w`, err)
	}
	base := path.Base(cleanPath)
	pr, pw := io.Pipe()
	go func() {
		defer func() { _ = result.Content.Close() }()
		tr := tar.NewReader(result.Content)
		for {
			header, err := tr.Next()
			if err != nil {
				_ = pw.CloseWithError(fmt.Errorf(`文件归档不完整: %w`, err))
				return
			}
			entryName := strings.TrimPrefix(strings.TrimPrefix(header.Name, `./`), `/`)
			if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
				continue
			}
			if entryName != base && !strings.HasSuffix(entryName, `/`+base) {
				continue
			}
			_, copyErr := io.Copy(pw, io.LimitReader(tr, maxContainerFileSize))
			if copyErr != nil {
				_ = pw.CloseWithError(copyErr)
				return
			}
			_ = pw.Close()
			return
		}
	}()
	return &ContainerFileDownload{Name: base, Size: stat.Stat.Size, Reader: pr}, nil
}

// UploadContainerFile 把文件写入容器内目录；filename 只能是单层文件名。
func (s *Service) UploadContainerFile(params containerdata.ContainerFileUploadParams) error {
	if params.Size <= 0 || params.Size > maxContainerFileSize {
		return fmt.Errorf(`文件大小必须在 1 字节到 %s 之间`, humanBytes(maxContainerFileSize))
	}
	cleanDir, err := normalizeContainerPath(params.TargetDir)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(params.Filename)
	if name == `` || path.Base(name) != name || strings.Contains(name, `/`) {
		return errors.New(`文件名不合法`)
	}
	cli, err := s.fileEngine(params.Endpoint)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), containerFileTimeout)
	defer cancel()

	stat, err := cli.ContainerStatPath(ctx, params.ContainerID, client.ContainerStatPathOptions{Path: cleanDir})
	if err != nil {
		return fmt.Errorf(`目标目录不可读: %w`, err)
	}
	if !stat.Stat.Mode.IsDir() {
		return errors.New(`上传目标必须是目录`)
	}

	pr, pw := io.Pipe()
	go func() {
		tw := tar.NewWriter(pw)
		header := &tar.Header{
			Name:    name,
			Mode:    0o644,
			Size:    params.Size,
			ModTime: time.Now(),
		}
		if err := tw.WriteHeader(header); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(tw, io.LimitReader(params.Content, params.Size)); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if err := tw.Close(); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()
	defer func() { _ = pr.Close() }()
	if _, err := cli.CopyToContainer(ctx, params.ContainerID, client.CopyToContainerOptions{
		DestinationPath: cleanDir,
		Content:         pr,
	}); err != nil {
		return fmt.Errorf(`写入容器文件失败: %w`, err)
	}
	return nil
}

// fileEngine 解析引擎并校验文件管理能力。
func (s *Service) fileEngine(endpoint string) (*client.Client, error) {
	engine, err := resolveEngineTarget(endpoint)
	if err != nil {
		return nil, err
	}
	caps, err := s.EngineCapabilities(engine.Kind, engine.Endpoint)
	if err != nil {
		return nil, err
	}
	if f, ok := caps.Features[containerdata.CapContainerFiles]; !ok || !f.Enabled {
		reason := `当前引擎不支持容器文件管理`
		if f.Reason != `` {
			reason = f.Reason
		}
		return nil, errors.New(reason)
	}
	return newClientAt(engine.Endpoint)
}

// normalizeContainerPath 收敛容器内路径：空=根，拒绝相对路径中的 ..
func normalizeContainerPath(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if clean == `` {
		return `/`, nil
	}
	if strings.Contains(clean, "\x00") {
		return ``, errors.New(`路径含非法字符`)
	}
	clean = path.Clean(clean)
	if !strings.HasPrefix(clean, `/`) {
		clean = `/` + clean
	}
	if clean == `/.` {
		clean = `/`
	}
	return clean, nil
}
