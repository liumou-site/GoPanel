package lxcapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/moby/moby/api/types/container"
)

// exec.go 适配桥的容器终端（Docker exec 协议 → lxc-attach）实现。
//
// 两个 Docker 终端协议要点（缺一不可，否则前端终端连不上）：
//  1. exec start 的 Hijack 必须先写 101 升级响应头，moby 客户端校验
//     101 Switching Protocols 后才把连接当裸流使用；
//  2. TTY exec 要跑在宿主机 pty 对上：lxc-attach 仅在自身 stdin 是终端时
//     给容器内进程真正的交互式 TTY，直接接管道的话 shell 无回显无行编辑。

var (
	execMu   sync.Mutex
	execIDs  = map[string]execSpec{}
	execPTYs = map[string]*os.File{}
	execSeq  = 0
)

// execSpec 一次 exec 创建请求的配置（start 前暂存）。
type execSpec struct {
	name string
	cmd  []string
	tty  bool
	size [2]uint // 终端尺寸 [rows, cols]，缺省 24x80
}

// execHandshake Docker hijack 协议要求的 101 升级响应头。
const execHandshake = "HTTP/1.1 101 UPGRADED\r\n" +
	"Content-Type: application/vnd.docker.raw-stream\r\n" +
	"Connection: Upgrade\r\nUpgrade: tcp\r\n\r\n"

// handleExecCreate 创建 exec 实例（POST /containers/<name>/exec）。
func handleExecCreate(w http.ResponseWriter, r *http.Request, name string) {
	var body struct {
		Cmd         []string `json:"Cmd"`
		Tty         bool     `json:"Tty"`
		ConsoleSize *[2]uint `json:"ConsoleSize"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, `exec 请求体非法`)
		return
	}
	size := [2]uint{24, 80}
	if body.ConsoleSize != nil && validTermSize(body.ConsoleSize[0]) && validTermSize(body.ConsoleSize[1]) {
		size = *body.ConsoleSize
	}
	execMu.Lock()
	execSeq++
	id := fmt.Sprintf(`lxc-exec-%d-%d`, time.Now().UnixNano(), execSeq)
	execIDs[id] = execSpec{name: name, cmd: body.Cmd, tty: body.Tty, size: size}
	execMu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]string{`Id`: id})
}

// handleExecSub exec 实例操作分发（/exec/<id>/<action>）。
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
		handleExecResize(w, r, parts[0])
	default:
		writeDockerError(w, http.StatusNotFound, `未知 exec 操作`)
	}
}

// handleExecResize 前端窗口尺寸变化 → 同步到 exec 的 pty（无 pty 的 exec 视作成功）。
func handleExecResize(w http.ResponseWriter, r *http.Request, execID string) {
	rows, _ := strconv.Atoi(r.URL.Query().Get(`h`))
	cols, _ := strconv.Atoi(r.URL.Query().Get(`w`))
	execMu.Lock()
	ptmx := execPTYs[execID]
	execMu.Unlock()
	if ptmx != nil && validTermSize(uint(rows)) && validTermSize(uint(cols)) {
		_ = pty.Setsize(ptmx, &pty.Winsize{Rows: termUint16(rows), Cols: termUint16(cols)})
	}
	w.WriteHeader(http.StatusOK)
}

// validTermSize 终端尺寸合法区间（与前端 / 终端桥的约束一致）。
func validTermSize(v uint) bool { return v >= 2 && v <= 500 }

// termUint16 终端尺寸转 uint16：先钳制到合法上限以内再转换，杜绝溢出。
func termUint16(v int) uint16 {
	const maxTermSize = 500
	if v < 2 {
		v = 2
	}
	if v > maxTermSize {
		v = maxTermSize
	}
	return uint16(v) // #nosec G115 -- 已钳制到 [2,500]，转换不会溢出
}

// handleExecStart 启动 exec 并把连接交给调用方（POST /exec/<id>/start）。
func handleExecStart(w http.ResponseWriter, r *http.Request, execID string) {
	execMu.Lock()
	spec, ok := execIDs[execID]
	delete(execIDs, execID)
	execMu.Unlock()
	if !ok || strings.Compare(spec.name, ``) == 0 {
		writeDockerError(w, http.StatusNotFound, `exec 实例不存在或已过期`)
		return
	}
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
	args := append([]string{`-P`, lxcPath(), `-n`, spec.name, `--`}, cmd...)
	// #nosec G204 G702 -- 固定调用 lxc-attach，参数不经过 shell。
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
	// 先写 101 升级响应头（Docker hijack 协议握手），之后连接才是裸流。
	if _, err := io.WriteString(conn, execHandshake); err != nil {
		return
	}
	if tty {
		runTTYExec(conn, execID, c, spec.size)
		return
	}
	runFrameExec(conn, c)
}

// runTTYExec TTY exec：lxc-attach 跑在宿主机 pty 对上，容器内进程拿到真 TTY；
// pty 同时支撑 resize。客户端断开即关 pty，shell 收到挂断自行退出。
func runTTYExec(conn net.Conn, execID string, c *exec.Cmd, size [2]uint) {
	ptmx, err := pty.StartWithSize(c, &pty.Winsize{
		Rows: termUint16(int(size[0])), Cols: termUint16(int(size[1])), // #nosec G115 -- size 创建 exec 时经 validTermSize 限定 [2,500]
	})
	if err != nil {
		_, _ = io.WriteString(conn, `启动 LXC 终端失败: `+err.Error())
		return
	}
	execMu.Lock()
	execPTYs[execID] = ptmx
	execMu.Unlock()
	defer func() {
		execMu.Lock()
		delete(execPTYs, execID)
		execMu.Unlock()
		_ = ptmx.Close()
	}()
	go func() {
		_, _ = io.Copy(ptmx, conn) // 键盘输入 → pty
		_ = ptmx.Close()           // 客户端断开 → 关 pty 结束会话
	}()
	_, _ = io.Copy(conn, ptmx) // pty 输出 → 客户端
	_ = c.Wait()
}

// runFrameExec 非 TTY exec：stdout/stderr 用 Docker 8 字节帧复用输出。
func runFrameExec(conn net.Conn, c *exec.Cmd) {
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
	// 必须先等两个管道读到 EOF，再 Wait：Wait 会关闭 StdoutPipe/StderrPipe，
	// 提前调用会偶发丢帧（测试里表现为 stdout 为空）。
	wg.Wait()
	_ = c.Wait()
}
