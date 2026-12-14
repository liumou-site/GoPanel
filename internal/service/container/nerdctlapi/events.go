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
	"strconv"
	"strings"
	"time"
)

// nerdctlEvent 是 nerdctl events --format '{{json .}}' 的单行结构。
// Event 字段本身是 JSON 字符串，需二次解码。
type nerdctlEvent struct {
	Timestamp time.Time       `json:"Timestamp"`
	ID        string          `json:"ID"`
	Namespace string          `json:"Namespace"`
	Topic     string          `json:"Topic"`
	Status    string          `json:"Status"`
	Event     json.RawMessage `json:"Event"`
}

type nerdctlEventPayload struct {
	ID          string            `json:"id"`
	ContainerID string            `json:"container_id"`
	Image       string            `json:"image"`
	ExitStatus  *int              `json:"exit_status"`
	ExitCode    *int              `json:"exit_code"`
	Labels      map[string]string `json:"labels"`
	SnapshotKey string            `json:"snapshot_key"`
	PID         int               `json:"pid"`
}

// handleEvents 把 nerdctl 的 containerd topic 事件流翻译成 Docker Engine
// events JSON 行。nerdctl events 会同时输出 moby namespace 的 Docker 事件，
// 必须只保留当前 namespace，避免面板看到别的引擎的事件。
func handleEvents(w http.ResponseWriter, r *http.Request) {
	if strings.Compare(r.Method, http.MethodGet) != 0 {
		writeDockerError(w, http.StatusMethodNotAllowed, `只支持 GET /events`)
		return
	}
	since, err := parseEventTime(r.URL.Query().Get(`since`))
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, `since 参数非法: `+err.Error())
		return
	}
	until, err := parseEventTime(r.URL.Query().Get(`until`))
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, `until 参数非法: `+err.Error())
		return
	}
	namespace := eventNamespace()
	names := listContainerNames(r.Context())
	cmd := command(r.Context(), `events`, `--format`, `{{json .}}`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `启动 nerdctl events 失败: `+err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	streamDockerEvents(w, stdout, dockerEventContext{
		namespace: namespace,
		since:     since,
		until:     until,
		names:     names,
		flusher:   flusher,
	})
	_ = cmd.Wait()
}

type dockerEventContext struct {
	namespace string
	since     time.Time
	until     time.Time
	names     map[string]string
	flusher   http.Flusher
}

func streamDockerEvents(w io.Writer, stdout io.Reader, opt dockerEventContext) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		message, ok := buildDockerEvent(scanner.Text(), opt)
		if !ok {
			continue
		}
		body, err := json.Marshal(message)
		if err != nil {
			continue
		}
		if _, err := w.Write(append(body, '\n')); err != nil {
			break
		}
		if opt.flusher != nil {
			opt.flusher.Flush()
		}
	}
}

func buildDockerEvent(line string, opt dockerEventContext) (map[string]any, bool) {
	line = strings.TrimSpace(line)
	if strings.Compare(line, ``) == 0 {
		return nil, false
	}
	var raw nerdctlEvent
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return nil, false
	}
	if strings.Compare(raw.Namespace, opt.namespace) != 0 {
		return nil, false
	}
	if !opt.since.IsZero() && raw.Timestamp.Before(opt.since) {
		return nil, false
	}
	if !opt.until.IsZero() && raw.Timestamp.After(opt.until) {
		return nil, false
	}
	payload := decodeEventPayload(raw.Event)
	action, id := dockerEventAction(raw.Topic, raw.ID, &payload)
	if strings.Compare(action, ``) == 0 || strings.Compare(id, ``) == 0 {
		return nil, false
	}
	name := eventContainerName(id, &payload, opt.names)
	attributes := map[string]string{`name`: name}
	if strings.Compare(payload.Image, ``) != 0 {
		attributes[`image`] = payload.Image
	}
	if exitCode := eventExitCode(&payload); exitCode != nil {
		attributes[`exitCode`] = strconv.Itoa(*exitCode)
	}
	return map[string]any{
		`status`: action,
		`id`:     id,
		`from`:   payload.Image,
		`Type`:   `container`,
		`Action`: action,
		`scope`:  `local`,
		`Actor`: map[string]any{
			`ID`:         id,
			`Attributes`: attributes,
		},
		`time`:     raw.Timestamp.Unix(),
		`timeNano`: raw.Timestamp.UnixNano(),
	}, true
}

func decodeEventPayload(raw json.RawMessage) nerdctlEventPayload {
	var payload nerdctlEventPayload
	if len(raw) == 0 {
		return payload
	}
	var eventText string
	if err := json.Unmarshal(raw, &eventText); err == nil {
		_ = json.Unmarshal([]byte(eventText), &payload)
	} else {
		_ = json.Unmarshal(raw, &payload)
	}
	return payload
}

func eventContainerName(id string, payload *nerdctlEventPayload, names map[string]string) string {
	name := payload.Labels[`nerdctl/name`]
	if strings.Compare(name, ``) == 0 {
		name = names[id]
	}
	if strings.Compare(name, ``) == 0 && strings.Compare(payload.ID, ``) != 0 {
		name = names[payload.ID]
	}
	return name
}

func eventExitCode(payload *nerdctlEventPayload) *int {
	if payload.ExitStatus != nil {
		return payload.ExitStatus
	}
	return payload.ExitCode
}

func dockerEventAction(topic, id string, payload *nerdctlEventPayload) (string, string) {
	switch topic {
	case `/containers/create`:
		return `create`, firstNonEmpty(payload.ID, id)
	case `/containers/update`:
		return `update`, firstNonEmpty(payload.ID, id)
	case `/containers/delete`:
		return `destroy`, firstNonEmpty(payload.ID, id)
	case `/tasks/start`:
		return `start`, firstNonEmpty(payload.ContainerID, id)
	case `/tasks/exit`:
		return `die`, firstNonEmpty(payload.ContainerID, id)
	case `/tasks/paused`:
		return `pause`, firstNonEmpty(payload.ContainerID, id)
	case `/tasks/resumed`:
		return `unpause`, firstNonEmpty(payload.ContainerID, id)
	case `/tasks/oom`:
		return `oom`, firstNonEmpty(payload.ContainerID, id)
	default:
		return ``, ``
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.Compare(strings.TrimSpace(value), ``) != 0 {
			return strings.TrimSpace(value)
		}
	}
	return ``
}

func eventNamespace() string {
	if ns := strings.TrimSpace(os.Getenv(`NERDCTL_NAMESPACE`)); strings.Compare(ns, ``) != 0 {
		return ns
	}
	return `default`
}

func parseEventTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 {
		return time.Time{}, nil
	}
	if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(seconds, 0), nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, `2006-01-02T15:04:05.999999999Z0700`} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf(`无法解析时间 %q`, raw)
}

// listContainerNames 在事件流开始时取一次容器 ID -> 名称映射；新容器在
// /containers/update 事件里会带 nerdctl/name 标签，后续事件即可补上名称。
func listContainerNames(ctx context.Context) map[string]string {
	out, err := run(ctx, `ps`, `-a`, `--no-trunc`, `--format`, `{{json .}}`)
	if err != nil {
		return map[string]string{}
	}
	names := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		var item struct {
			ID    string `json:"ID"`
			Names string `json:"Names"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		id := strings.TrimSpace(item.ID)
		name := strings.TrimSpace(item.Names)
		if strings.Compare(id, ``) != 0 && strings.Compare(name, ``) != 0 {
			names[id] = name
		}
	}
	return names
}
