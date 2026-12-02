package nerdctlapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func handleContainerSub(w http.ResponseWriter, r *http.Request, rest string) {
	ref, sub := rest, ``
	if i := strings.Index(rest, `/`); i >= 0 {
		ref, sub = rest[:i], rest[i+1:]
	}
	ref, _ = url.PathUnescape(ref)
	switch {
	case sub == `json` && r.Method == http.MethodGet:
		handleInspect(w, ref)
	case sub == `start` && r.Method == http.MethodPost:
		simpleAction(w, `start`, ref)
	case sub == `stop` && r.Method == http.MethodPost:
		simpleAction(w, `stop`, ref)
	case sub == `restart` && r.Method == http.MethodPost:
		simpleAction(w, `restart`, ref)
	case sub == `kill` && r.Method == http.MethodPost:
		simpleAction(w, `kill`, ref)
	case sub == `rename` && r.Method == http.MethodPost:
		name := r.URL.Query().Get(`name`)
		if name == `` {
			writeDockerError(w, http.StatusBadRequest, `缺少 name`)
			return
		}
		if _, err := run(r.Context(), `rename`, ref, name); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case sub == `logs` && r.Method == http.MethodGet:
		handleLogs(w, r, ref)
	case sub == `stats` && r.Method == http.MethodGet:
		handleStats(w, r, ref)
	case sub == `exec` && r.Method == http.MethodPost:
		handleExecCreate(w, r, ref)
	case sub == `wait` && r.Method == http.MethodPost:
		handleWait(w, r, ref)
	case sub == `commit` && r.Method == http.MethodPost:
		handleCommit(w, r, ref)
	case sub == `archive` && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		handleArchive(w, r, ref)
	case sub == `resize` || sub == `top` || sub == `changes`:
		writeJSON(w, http.StatusOK, map[string]any{})
	case sub == `` && r.Method == http.MethodDelete:
		args := []string{`rm`}
		if r.URL.Query().Get(`force`) == `1` {
			args = append(args, `-f`)
		}
		if r.URL.Query().Get(`v`) == `1` {
			args = append(args, `-v`)
		}
		args = append(args, ref)
		if _, err := run(r.Context(), args...); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥不支持: `+r.Method+` `+sub)
	}
}

func handleInspect(w http.ResponseWriter, ref string) {
	out, err := run(context.Background(), append([]string{`inspect`}, ref)...)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, err.Error())
		return
	}
	var list []json.RawMessage
	if err := json.Unmarshal(out, &list); err != nil || len(list) == 0 {
		writeDockerError(w, http.StatusNotFound, `容器不存在: `+ref)
		return
	}
	w.Header().Set(`Content-Type`, `application/json`)
	_, _ = w.Write(list[0])
}

func simpleAction(w http.ResponseWriter, action, ref string) {
	if _, err := run(context.Background(), action, ref); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleLogs(w http.ResponseWriter, r *http.Request, ref string) {
	tty := false
	if out, err := run(r.Context(), `inspect`, ref); err == nil {
		var list []struct {
			Config struct {
				Tty bool `json:"Tty"`
			} `json:"Config"`
		}
		_ = json.Unmarshal(out, &list)
		if len(list) > 0 {
			tty = list[0].Config.Tty
		}
	}
	args := []string{`logs`}
	if r.URL.Query().Get(`timestamps`) == `1` {
		args = append(args, `--timestamps`)
	}
	if v := r.URL.Query().Get(`tail`); v != `` {
		args = append(args, `--tail`, v)
	}
	if v := r.URL.Query().Get(`since`); v != `` {
		args = append(args, `--since`, v)
	}
	if v := r.URL.Query().Get(`until`); v != `` {
		args = append(args, `--until`, v)
	}
	follow := r.URL.Query().Get(`follow`) == `1`
	if follow {
		args = append(args, `--follow`)
	}
	args = append(args, ref)
	contentType := `application/vnd.docker.multiplexed-stream`
	writer := io.Writer(w)
	if tty {
		contentType = `application/vnd.docker.raw-stream`
	} else {
		writer = &frameWriter{dst: w, stream: 1}
	}
	w.Header().Set(`Content-Type`, contentType)
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if follow {
		runLogsFollow(r.Context(), writer, args)
		return
	}
	_ = runStream(r.Context(), writer, writer, args...)
}

func runLogsFollow(ctx context.Context, dst io.Writer, args []string) {
	cmd := command(ctx, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_, _ = io.WriteString(dst, err.Error())
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		_, _ = io.WriteString(dst, err.Error())
		return
	}
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		_, _ = fmt.Fprintln(dst, scanner.Text())
	}
	_ = cmd.Wait()
}

func handleWait(w http.ResponseWriter, r *http.Request, ref string) {
	out, err := run(r.Context(), `wait`, ref)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	code, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	writeJSON(w, http.StatusOK, map[string]int{`StatusCode`: code})
}

func handleCommit(w http.ResponseWriter, r *http.Request, ref string) {
	repo := r.URL.Query().Get(`repo`)
	tag := r.URL.Query().Get(`tag`)
	args := []string{`commit`}
	if repo != `` {
		image := repo
		if tag != `` {
			image += `:` + tag
		}
		if comment := r.URL.Query().Get(`comment`); comment != `` {
			args = append(args, `--message`, comment)
		}
		args = append(args, image)
	}
	args = append(args, ref)
	out, err := run(r.Context(), args...)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{`Id`: strings.TrimSpace(string(out))})
}
