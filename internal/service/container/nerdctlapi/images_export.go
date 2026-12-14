package nerdctlapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const imageSaveTimeout = 30 * time.Minute

// handleImageGet 对应 Docker GET /images/get：把 nerdctl save 的 stdout
// 直接作为 tar 流返回。Docker 客户端会按 names 重复参数传入镜像引用；
// 面板同步任务的日志里可能把多个名字拼成逗号分隔，这里两种都兼容。
func handleImageGet(w http.ResponseWriter, r *http.Request) {
	names := imageSaveNames(r.URL.Query())
	if len(names) == 0 {
		writeDockerError(w, http.StatusBadRequest, `缺少 names`)
		return
	}
	if _, err := run(r.Context(), append([]string{`image`, `inspect`}, names...)...); err != nil {
		writeDockerError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/x-tar`)
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	args := append([]string{`save`}, names...)
	if err := runStreamTimeout(r.Context(), imageSaveTimeout, outputWriters{stdout: w, stderr: io.Discard}, args...); err != nil {
		// tar 流已经开始，无法再写 JSON 错误；断开连接由调用方感知。
		return
	}
}

func imageSaveNames(query url.Values) []string {
	names := make([]string, 0, 8)
	seen := map[string]bool{}
	for _, raw := range query[`names`] {
		for _, part := range strings.Split(raw, `,`) {
			name := strings.TrimSpace(part)
			if strings.Compare(name, ``) == 0 || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

type outputWriters struct {
	stdout, stderr io.Writer
}

func runStreamTimeout(ctx context.Context, timeout time.Duration, out outputWriters, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := command(ctx, args...)
	cmd.Stdout, cmd.Stderr = out.stdout, out.stderr
	return cmd.Run()
}
