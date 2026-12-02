package lxcapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
)

// handleLogs 读取 LXC 日志。LXC 默认写到 /var/log/lxc/<name>.log（部分
// 发行版是 lxc-<name>.log）；找不到文件时返回空流，不当作失败。
func handleLogs(w http.ResponseWriter, r *http.Request, name string) {
	cfg := readContainerConfig(name)
	paths := []string{}
	if v := cfg.values[`lxc.log.file`]; v != `` {
		paths = append(paths, v)
	}
	paths = append(paths,
		filepath.Join(`/var/log/lxc`, name+`.log`),
		filepath.Join(`/var/log/lxc`, `lxc-`+name+`.log`),
	)
	var file *os.File
	for _, path := range paths {
		// #nosec G304 G703 -- 日志路径来自固定 /var/log/lxc 列表，文件名由容器名校验后拼接。
		f, err := os.Open(path)
		if err == nil {
			file = f
			break
		}
	}
	if file == nil {
		w.Header().Set(`Content-Type`, `application/octet-stream`)
		w.WriteHeader(http.StatusOK)
		return
	}
	defer func() { _ = file.Close() }()

	tail, _ := strconv.Atoi(r.URL.Query().Get(`tail`))
	if tail > 0 {
		frameLogTail(file, tail, w)
		return
	}
	if r.URL.Query().Get(`follow`) == `1` || r.URL.Query().Get(`follow`) == `true` {
		followLog(w, r.Context(), file)
		return
	}
	bw := newFrameWriter(w)
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		if _, err := bw.Write([]byte(sc.Text() + "\n")); err != nil {
			return
		}
	}
}

func frameLogTail(file *os.File, tail int, w http.ResponseWriter) {
	lines := []string{}
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		lines = append(lines, sc.Text())
		if len(lines) > tail {
			lines = lines[1:]
		}
	}
	bw := newFrameWriter(w)
	for _, line := range lines {
		_, _ = bw.Write([]byte(line + "\n"))
	}
}

func followLog(w http.ResponseWriter, ctx context.Context, file *os.File) {
	flusher, _ := w.(http.Flusher)
	bw := newFrameWriter(w)
	reader := bufio.NewReader(file)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			_, _ = bw.Write([]byte(line))
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err == io.EOF {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if err != nil {
			return
		}
	}
}

func handleStats(w http.ResponseWriter, name string) {
	out, _ := runLXCTimeout(`info`, 10*time.Second, `-n`, name, `-S`, `-H`)
	memUsage, memLimit := int64(0), int64(0)
	cpuSeconds := 0.0
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == `` {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, `memory use:`):
			memUsage = parseLXCSize(strings.TrimSpace(line[len(`memory use:`):]))
		case strings.HasPrefix(lower, `memory limit:`):
			memLimit = parseLXCSize(strings.TrimSpace(line[len(`memory limit:`):]))
		case strings.HasPrefix(lower, `cpu use:`):
			cpuSeconds = parseLXCDuration(strings.TrimSpace(line[len(`cpu use:`):]))
		}
	}
	if memLimit == 0 {
		memLimit = readContainerConfig(name).memoryLimit()
	}
	writeJSON(w, http.StatusOK, container.StatsResponse{
		ID:     name,
		Name:   name,
		Read:   time.Now(),
		OSType: `linux`,
		MemoryStats: container.MemoryStats{
			Usage: uint64(memUsage),
			Limit: uint64(memLimit),
		},
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: uint64(cpuSeconds * 1e9)},
			SystemUsage: 1,
		},
	})
}

var (
	execMu  sync.Mutex
	execIDs = map[string]execSpec{}
	execSeq = 0
)

type execSpec struct {
	name string
	cmd  []string
	tty  bool
}

func handleExecCreate(w http.ResponseWriter, r *http.Request, name string) {
	var body struct {
		Cmd []string `json:"Cmd"`
		Tty bool     `json:"Tty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, `exec 请求体非法`)
		return
	}
	execMu.Lock()
	execSeq++
	id := fmt.Sprintf(`lxc-exec-%d-%d`, time.Now().UnixNano(), execSeq)
	execIDs[id] = execSpec{name: name, cmd: body.Cmd, tty: body.Tty}
	execMu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]string{`Id`: id})
}

func handleExecSub(w http.ResponseWriter, r *http.Request, rest string) {
	parts := strings.SplitN(strings.Trim(rest, `/`), `/`, 2)
	if len(parts) != 2 {
		writeDockerError(w, http.StatusNotFound, `exec 路径非法`)
		return
	}
	switch parts[1] {
	case `start`:
		handleExecStart(w, r, parts[0])
	case `json`:
		writeJSON(w, http.StatusOK, container.ExecInspectResponse{ContainerID: parts[0]})
	case `resize`:
		w.WriteHeader(http.StatusOK)
	default:
		writeDockerError(w, http.StatusNotFound, `未知 exec 操作`)
	}
}

func handleExecStart(w http.ResponseWriter, r *http.Request, execID string) {
	execMu.Lock()
	spec, ok := execIDs[execID]
	delete(execIDs, execID)
	execMu.Unlock()
	if !ok || spec.name == `` {
		writeDockerError(w, http.StatusNotFound, `exec 实例不存在或已过期`)
		return
	}
	name := spec.name
	var body struct {
		Detach bool     `json:"Detach"`
		Tty    bool     `json:"Tty"`
		Cmd    []string `json:"Cmd"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	cmd := body.Cmd
	if len(cmd) == 0 {
		cmd = spec.cmd
	}
	if len(cmd) == 0 {
		cmd = []string{`sh`}
	}
	tty := body.Tty || spec.tty
	args := append([]string{`-P`, lxcPath(), `-n`, name, `--`}, cmd...)
	// #nosec G204 G702 -- exec.Command 直接调用固定 lxc-attach，不经过 shell。
	c := exec.Command(`lxc-attach`, args...)
	if body.Detach {
		if err := c.Start(); err != nil {
			writeDockerError(w, http.StatusInternalServerError, `启动 LXC exec 失败: `+err.Error())
			return
		}
		_ = c.Process.Release()
		w.WriteHeader(http.StatusOK)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		writeDockerError(w, http.StatusInternalServerError, `当前连接不支持 Hijack`)
		return
	}
	conn, _, err := hj.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	if tty {
		c.Stdin, c.Stdout, c.Stderr = conn, conn, conn
		if err := c.Start(); err != nil {
			_, _ = conn.Write([]byte(err.Error()))
			return
		}
		_ = c.Wait()
		return
	}
	bw := newFrameWriter(conn)
	stdout, _ := c.StdoutPipe()
	stderr, _ := c.StderrPipe()
	if err := c.Start(); err != nil {
		_, _ = conn.Write([]byte(err.Error()))
		return
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(bw, stdout) }()
	go func() { defer wg.Done(); _, _ = io.Copy(bw, stderr) }()
	_ = c.Wait()
	wg.Wait()
}
