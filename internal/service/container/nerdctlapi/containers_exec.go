package nerdctlapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"path"
	"strings"
	"sync"

	"github.com/moby/moby/api/types/container"
)

func handleArchive(w http.ResponseWriter, r *http.Request, ref string) {
	p := r.URL.Query().Get(`path`)
	if strings.Compare(p, ``) == 0 {
		p = `/`
	}
	dir, base := path.Split(p)
	if strings.Compare(base, ``) == 0 || strings.Compare(base, `.`) == 0 {
		dir, base = `/`, `.`
	}
	out, err := run(r.Context(), `exec`, ref, `tar`, `-cf`, `-`, `-C`, dir, base)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/x-tar`)
	// #nosec G705 -- 输出是 tar 归档流而非 HTML，Content-Type 已固定。
	_, _ = w.Write(out)
}

// exec 记录与 Docker API 的 exec create/start 两段式对应。
var (
	execMu    sync.Mutex
	execByID  = map[string]*execRecord{}
	execOrder []string
)

type execRecord struct {
	Ref         string
	Cmd         []string
	Tty         bool
	AttachStdin bool
	Running     bool
	ExitCode    int
}

func handleExecCreate(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Cmd         []string `json:"Cmd"`
		Tty         bool     `json:"Tty"`
		AttachStdin bool     `json:"AttachStdin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Cmd) == 0 {
		writeDockerError(w, http.StatusBadRequest, `exec 命令为空`)
		return
	}
	id := newID()
	execMu.Lock()
	execByID[id] = &execRecord{Ref: ref, Cmd: body.Cmd, Tty: body.Tty, AttachStdin: body.AttachStdin}
	execOrder = append(execOrder, id)
	if len(execOrder) > 64 {
		delete(execByID, execOrder[0])
		execOrder = execOrder[1:]
	}
	execMu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]string{`Id`: id})
}

func handleExecSub(w http.ResponseWriter, r *http.Request, rest string) {
	id, sub := rest, ``
	if i := strings.Index(rest, `/`); i >= 0 {
		id, sub = rest[:i], rest[i+1:]
	}
	execMu.Lock()
	rec := execByID[id]
	execMu.Unlock()
	if rec == nil {
		writeDockerError(w, http.StatusNotFound, `exec 不存在`)
		return
	}
	switch {
	case strings.Compare(sub, `start`) == 0 && strings.Compare(r.Method, http.MethodPost) == 0:
		handleExecStart(w, r, rec)
	case strings.Compare(sub, `json`) == 0 && strings.Compare(r.Method, http.MethodGet) == 0:
		writeJSON(w, http.StatusOK, map[string]any{
			`ID`: id, `Running`: rec.Running, `ExitCode`: rec.ExitCode, `ProcessConfig`: map[string]any{},
		})
	case strings.Compare(sub, `resize`) == 0:
		w.WriteHeader(http.StatusOK)
	default:
		writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥不支持 exec `+sub)
	}
}

func handleExecStart(w http.ResponseWriter, r *http.Request, rec *execRecord) {
	rec.Running = true
	// Hijack 前把请求体读干净：ExecAttach 会带一个小 JSON body，留着未读
	// 数据会让服务端关闭连接时发出 RST，上层 stdcopy 读到的就是 reset。
	_, _ = io.Copy(io.Discard, r.Body)
	args := []string{`exec`}
	if rec.AttachStdin {
		args = append(args, `-i`)
	}
	if rec.Tty {
		args = append(args, `-t`)
	}
	args = append(args, rec.Ref)
	args = append(args, rec.Cmd...)
	hj, ok := w.(http.Hijacker)
	if !ok {
		out, err := run(r.Context(), args...)
		if err != nil {
			rec.ExitCode = 1
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rec.ExitCode = 0
		_, _ = w.Write(out)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = conn.Close() }()
	_, _ = buf.WriteString("HTTP/1.1 101 UPGRADED\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
	_ = buf.Flush()
	cmd := command(r.Context(), args...)
	if rec.Tty {
		cmd.Stdout = conn
		cmd.Stderr = conn
	} else {
		// 非 TTY exec 走 Docker 多路复用流：上层 stdcopy 才能分离 stdout/stderr。
		cmd.Stdout = &frameWriter{dst: conn, stream: 1}
		cmd.Stderr = &frameWriter{dst: conn, stream: 2}
	}
	if rec.AttachStdin {
		cmd.Stdin = conn
	}
	if err := cmd.Run(); err != nil {
		rec.ExitCode = 1
	} else {
		rec.ExitCode = 0
	}
	rec.Running = false
}

// keep os/exec imported in this file for future archive/exec extensions.
var _ = exec.ErrNotFound

// handleContainerCreate 把 Docker 创建参数翻译成 nerdctl create。
// 只覆盖面板创建页实际会用到的字段；未支持的字段在能力门禁中由前端隐藏。
func handleContainerCreate(w http.ResponseWriter, r *http.Request) {
	var body container.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, `解析创建参数失败: `+err.Error())
		return
	}
	if body.Config == nil || strings.Compare(body.Image, ``) == 0 {
		writeDockerError(w, http.StatusBadRequest, `缺少镜像`)
		return
	}
	args := buildCreateArgs(&body, r.URL.Query().Get(`name`))
	out, err := run(r.Context(), args...)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := strings.TrimSpace(string(out))
	if strings.Compare(id, ``) == 0 {
		id = newID()
	}
	writeJSON(w, http.StatusCreated, map[string]any{`Id`: id, `Warnings`: []string{}})
}
