package nerdctlapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
)

const (
	archiveCopyTimeout      = 10 * time.Minute
	maxArchiveExtractBytes  = int64(512 << 20)
	archivePathStatHeader   = `X-Docker-Container-Path-Stat`
	archiveDefaultFileMode  = 0o644
	archiveDefaultDirMode   = 0o750
	archiveTempDirPrefix    = `gopanel-nerdctl-archive-`
	archiveTempUploadPrefix = `gopanel-nerdctl-upload-`
)

// handleArchive 把 Docker 的容器归档接口映射到 nerdctl cp。
//
// nerdctl cp 支持运行中和已停止容器，但只接受宿主机路径，不能把 tar
// 直接写到 stdout / 从 stdin 读取；因此 GET/HEAD 先复制到临时目录，
// PUT 先解包到临时目录，再逐顶层条目写回容器。这样文件管理在停止
// 容器上也能工作，不再依赖容器内的 tar / shell。
func handleArchive(w http.ResponseWriter, r *http.Request, ref string) {
	clean, err := normalizeArchivePath(r.URL.Query().Get(`path`))
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	switch r.Method {
	case http.MethodHead:
		handleArchiveStat(w, r, ref, clean)
	case http.MethodGet:
		handleArchiveDownload(w, r, ref, clean)
	case http.MethodPut:
		handleArchiveUpload(w, r, ref, clean)
	default:
		writeDockerError(w, http.StatusMethodNotAllowed, `不支持的归档请求方法`)
	}
}

func handleArchiveStat(w http.ResponseWriter, r *http.Request, ref, clean string) {
	tmp, local, err := copyArchivePath(r.Context(), ref, clean)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, err.Error())
		return
	}
	// #nosec G703 -- tmp 来自 os.MkdirTemp，local 由 copyArchivePath 返回。
	defer func() { _ = os.RemoveAll(tmp) }()
	// #nosec G703 -- local 由 copyArchivePath 在 tmp 内解析。
	info, err := os.Lstat(local)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, `读取容器路径信息失败: `+err.Error())
		return
	}
	if err := writeArchiveStatHeader(w, archiveEntryName(clean), local, info); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}

func handleArchiveDownload(w http.ResponseWriter, r *http.Request, ref, clean string) {
	tmp, local, err := copyArchivePath(r.Context(), ref, clean)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, err.Error())
		return
	}
	// #nosec G703 -- tmp 来自 os.MkdirTemp，local 由 copyArchivePath 返回。
	defer func() { _ = os.RemoveAll(tmp) }()
	// #nosec G703 -- local 由 copyArchivePath 在 tmp 内解析。
	info, err := os.Lstat(local)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, `读取容器路径信息失败: `+err.Error())
		return
	}
	if err := writeArchiveStatHeader(w, archiveEntryName(clean), local, info); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/x-tar`)
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if err := streamArchive(r.Context(), w, archiveStreamPaths{tmp: tmp, local: local, clean: clean}); err != nil {
		// 响应头已经发出，无法再写 JSON 错误；断开连接让调用方感知归档不完整。
		return
	}
}

func handleArchiveUpload(w http.ResponseWriter, r *http.Request, ref, clean string) {
	tmp, err := os.MkdirTemp(``, archiveTempUploadPrefix)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, `创建上传临时目录失败: `+err.Error())
		return
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	top, err := extractTarToDir(r.Body, tmp)
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(top) == 0 {
		writeDockerError(w, http.StatusBadRequest, `上传归档为空`)
		return
	}
	dest := clean
	if !strings.HasSuffix(dest, `/`) {
		dest += `/`
	}
	for _, name := range top {
		src := filepath.Join(tmp, name)
		if _, err := runTimeout(r.Context(), archiveCopyTimeout, `cp`, src, ref+`:`+dest); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

func normalizeArchivePath(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if strings.Contains(clean, "\x00") {
		return ``, errors.New(`容器路径含非法字符`)
	}
	if strings.Compare(clean, ``) == 0 {
		return `/`, nil
	}
	clean = path.Clean(clean)
	if !strings.HasPrefix(clean, `/`) {
		clean = `/` + clean
	}
	if strings.Compare(clean, `/.`) == 0 {
		clean = `/`
	}
	return clean, nil
}

// copyArchivePath 把容器路径复制到宿主机临时目录，返回临时目录和本地路径。
func copyArchivePath(ctx context.Context, ref, clean string) (string, string, error) {
	tmp, err := os.MkdirTemp(``, archiveTempDirPrefix)
	if err != nil {
		return ``, ``, fmt.Errorf(`创建归档临时目录失败: %w`, err)
	}
	if strings.Compare(clean, `/`) == 0 {
		if err := copyArchiveRoot(ctx, ref, tmp); err != nil {
			_ = os.RemoveAll(tmp)
			return ``, ``, err
		}
		return tmp, tmp, nil
	}
	source := ref + `:` + clean
	if _, err := runTimeout(ctx, archiveCopyTimeout, `cp`, source, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return ``, ``, err
	}
	base := path.Base(clean)
	local := tmp
	if strings.Compare(clean, `/`) != 0 {
		local = filepath.Join(tmp, base)
		if _, err := os.Lstat(local); err != nil {
			// nerdctl cp 会跟随源路径的软链接，复制后名称可能变成目标名；
			// 单条目时回退到临时目录中的唯一顶层项。
			entries, readErr := os.ReadDir(tmp)
			if readErr != nil || len(entries) != 1 {
				_ = os.RemoveAll(tmp)
				return ``, ``, fmt.Errorf(`读取容器路径失败: %w`, err)
			}
			local = filepath.Join(tmp, entries[0].Name())
		}
	}
	return tmp, local, nil
}

func archiveEntryName(clean string) string {
	if strings.Compare(clean, `/`) == 0 {
		return `/`
	}
	return path.Base(clean)
}

func writeArchiveStatHeader(w http.ResponseWriter, name, local string, info os.FileInfo) error {
	stat := container.PathStat{
		Name:  name,
		Size:  info.Size(),
		Mode:  info.Mode(),
		Mtime: info.ModTime(),
	}
	if info.IsDir() {
		stat.Size = 0
		if strings.Compare(name, `/`) == 0 {
			stat.Mode = os.ModeDir | archiveDefaultDirMode
			stat.Mtime = time.Now()
		}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(local); err == nil {
			stat.LinkTarget = target
		}
	}
	raw, err := json.Marshal(stat)
	if err != nil {
		return fmt.Errorf(`编码路径信息失败: %w`, err)
	}
	w.Header().Set(archivePathStatHeader, base64.StdEncoding.EncodeToString(raw))
	return nil
}
