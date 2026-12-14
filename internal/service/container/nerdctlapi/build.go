package nerdctlapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const imageBuildTimeout = 30 * time.Minute

// handleBuild 对应 Docker POST /build：安全解包 Docker 构建上下文，
// 再把 query 参数翻译成 nerdctl build 的命令行参数，最后把构建输出
// 逐行包装成 Docker 的 {"stream":"..."} JSON 流。
func handleBuild(w http.ResponseWriter, r *http.Request) {
	if strings.Compare(r.Method, http.MethodPost) != 0 {
		writeDockerError(w, http.StatusMethodNotAllowed, `只支持 POST /build`)
		return
	}
	q := r.URL.Query()
	tags, dockerfile, err := parseBuildRequest(q)
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	tmp, args, err := prepareBuildContext(r.Body, q, dockerfile, tags)
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	// #nosec G703 -- tmp 来自 os.MkdirTemp，不接受外部输入。
	defer func() { _ = os.RemoveAll(tmp) }()
	streamBuildOutput(w, r, args)
}

func parseBuildRequest(q map[string][]string) ([]string, string, error) {
	tags := nonEmptyValues(q[`t`])
	if len(tags) == 0 {
		return nil, ``, fmt.Errorf(`至少需要一个镜像标签 t`)
	}
	dockerfile := strings.TrimSpace(firstQueryValue(q, `dockerfile`))
	if strings.Compare(dockerfile, ``) == 0 {
		dockerfile = `Dockerfile`
	}
	dockerfile = filepath.ToSlash(filepath.Clean(filepath.FromSlash(dockerfile)))
	if filepath.IsAbs(dockerfile) || dockerfile == `..` || strings.HasPrefix(dockerfile, `../`) {
		return nil, ``, fmt.Errorf(`Dockerfile 必须是构建上下文内的相对路径`)
	}
	return tags, dockerfile, nil
}

func prepareBuildContext(body io.Reader, q map[string][]string, dockerfile string, tags []string) (string, []string, error) {
	tmp, err := os.MkdirTemp(``, `gopanel-nerdctl-build-`)
	if err != nil {
		return ``, nil, fmt.Errorf(`创建构建临时目录失败: %w`, err)
	}
	cleanup := func(err error) (string, []string, error) {
		_ = os.RemoveAll(tmp)
		return ``, nil, err
	}
	if _, err := extractTarToDir(body, tmp); err != nil {
		return cleanup(err)
	}
	// #nosec G703 -- dockerfile 已校验为构建上下文内相对路径。
	if _, err := os.Stat(filepath.Join(tmp, filepath.FromSlash(dockerfile))); err != nil {
		return cleanup(fmt.Errorf(`构建上下文中不存在 Dockerfile: %s`, dockerfile))
	}
	args, err := buildArgsFromQuery(q, dockerfile, tags, tmp)
	if err != nil {
		return cleanup(err)
	}
	return tmp, args, nil
}

func streamBuildOutput(w http.ResponseWriter, r *http.Request, args []string) {
	ctx, cancel := context.WithTimeout(r.Context(), imageBuildTimeout)
	defer cancel()
	cmd := command(ctx, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `启动 nerdctl build 失败: `+err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	encoder := json.NewEncoder(w)
	writeBuildStream(stdout, encoder, flusher)
	waitErr := cmd.Wait()
	if waitErr == nil {
		return
	}
	writeBuildError(encoder, flusher, strings.TrimSpace(stderr.String()), waitErr)
}

func writeBuildStream(stdout io.Reader, encoder *json.Encoder, flusher http.Flusher) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), `\r`)
		if err := encoder.Encode(map[string]string{`stream`: line + `\n`}); err != nil {
			break
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func writeBuildError(encoder *json.Encoder, flusher http.Flusher, text string, waitErr error) {
	if strings.Compare(text, ``) == 0 {
		text = waitErr.Error()
	}
	_ = encoder.Encode(map[string]any{
		`error`:       text,
		`errorDetail`: map[string]string{`message`: text},
	})
	if flusher != nil {
		flusher.Flush()
	}
}

func buildArgsFromQuery(q map[string][]string, dockerfile string, tags []string, contextDir string) ([]string, error) {
	args := []string{`build`, `--progress`, `plain`, `--file`, dockerfile}
	for _, tag := range tags {
		args = append(args, `--tag`, tag)
	}
	buildArgs := map[string]*string{}
	if raw := firstQueryValue(q, `buildargs`); strings.Compare(raw, ``) != 0 {
		if err := json.Unmarshal([]byte(raw), &buildArgs); err != nil {
			return nil, fmt.Errorf(`解析 buildargs 失败: %w`, err)
		}
	}
	keys := make([]string, 0, len(buildArgs))
	for key := range buildArgs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := buildArgs[key]
		if value == nil {
			args = append(args, `--build-arg`, key)
			continue
		}
		args = append(args, `--build-arg`, key+`=`+*value)
	}
	labels := map[string]string{}
	if raw := firstQueryValue(q, `labels`); strings.Compare(raw, ``) != 0 {
		if err := json.Unmarshal([]byte(raw), &labels); err != nil {
			return nil, fmt.Errorf(`解析 labels 失败: %w`, err)
		}
	}
	labelKeys := make([]string, 0, len(labels))
	for key := range labels {
		labelKeys = append(labelKeys, key)
	}
	sort.Strings(labelKeys)
	for _, key := range labelKeys {
		args = append(args, `--label`, key+`=`+labels[key])
	}
	if network := strings.TrimSpace(firstQueryValue(q, `networkmode`)); strings.Compare(network, ``) != 0 && strings.Compare(network, `default`) != 0 {
		args = append(args, `--network`, network)
	}
	if platform := strings.TrimSpace(firstQueryValue(q, `platform`)); strings.Compare(platform, ``) != 0 {
		args = append(args, `--platform`, platform)
	}
	if target := strings.TrimSpace(firstQueryValue(q, `target`)); strings.Compare(target, ``) != 0 {
		args = append(args, `--target`, target)
	}
	if strings.Compare(firstQueryValue(q, `nocache`), `1`) == 0 {
		args = append(args, `--no-cache`)
	}
	if strings.Compare(firstQueryValue(q, `pull`), `1`) == 0 {
		args = append(args, `--pull`)
	}
	if strings.Compare(firstQueryValue(q, `rm`), `0`) == 0 {
		args = append(args, `--rm=false`)
	}
	if strings.Compare(firstQueryValue(q, `q`), `1`) == 0 {
		args = append(args, `--quiet`)
	}
	args = append(args, contextDir)
	return args, nil
}

func firstQueryValue(q map[string][]string, key string) string {
	if values := q[key]; len(values) > 0 {
		return values[0]
	}
	return ``
}

func nonEmptyValues(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if strings.Compare(value, ``) == 0 || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
