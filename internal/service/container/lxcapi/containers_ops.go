package lxcapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func handleContainerSub(w http.ResponseWriter, r *http.Request, rest string) {
	parts := strings.SplitN(strings.Trim(rest, `/`), `/`, 2)
	if len(parts) == 0 || strings.Compare(parts[0], ``) == 0 {
		writeDockerError(w, http.StatusNotFound, `容器名不能为空`)
		return
	}
	name, err := url.PathUnescape(parts[0])
	if err != nil {
		writeDockerError(w, http.StatusBadRequest, `容器名非法`)
		return
	}
	exists, err := containerExists(name)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !exists {
		writeDockerError(w, http.StatusNotFound, `No such container: `+name)
		return
	}
	action := ``
	if len(parts) == 2 {
		action = parts[1]
	}
	if strings.Compare(r.Method, http.MethodDelete) == 0 && strings.Compare(action, ``) == 0 {
		handleRemove(w, r, name)
		return
	}
	switch action {
	case ``, `json`:
		handleInspect(w, name)
	case `start`:
		handleStart(w, name)
	case `stop`:
		handleStop(w, r, name)
	case `restart`:
		handleRestart(w, r, name)
	case `kill`:
		handleKill(w, name)
	case `pause`:
		handlePause(w, name)
	case `unpause`:
		handleUnpause(w, name)
	case `rename`:
		handleRename(w, r, name)
	case `logs`:
		handleLogs(w, r, name)
	case `stats`:
		handleStats(w, name)
	case `top`:
		writeJSON(w, http.StatusOK, map[string]any{`Titles`: []string{}, `Processes`: [][]string{}})
	case `changes`:
		writeJSON(w, http.StatusOK, []any{})
	case `resize`:
		w.WriteHeader(http.StatusOK)
	case `wait`:
		writeJSON(w, http.StatusOK, map[string]any{`StatusCode`: 0})
	case `exec`:
		handleExecCreate(w, r, name)
	case `export`, `commit`, `archive`:
		writeDockerError(w, http.StatusNotImplemented, `LXC 引擎不支持导出 / 提交 / 文件归档接口`)
	default:
		writeDockerError(w, http.StatusNotFound, `未知 LXC 容器操作: `+action)
	}
}

func handleInspect(w http.ResponseWriter, name string) {
	writeJSON(w, http.StatusOK, inspectOf(name))
}

func handleStart(w http.ResponseWriter, name string) {
	status, _, _, _ := containerState(name)
	if strings.EqualFold(status, `running`) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := runLXCTimeout(`start`, 60*time.Second, `-n`, name, `-d`); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `启动 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func stopArg(r *http.Request) (int, []string) {
	timeout := 10
	if v := r.URL.Query().Get(`t`); strings.Compare(v, ``) != 0 {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			timeout = n
		}
	}
	return timeout, []string{`-t`, strconv.Itoa(timeout)}
}

func handleStop(w http.ResponseWriter, r *http.Request, name string) {
	status, _, _, _ := containerState(name)
	if strings.EqualFold(status, `exited`) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	timeout, timeoutArgs := stopArg(r)
	args := append([]string{`-n`, name}, timeoutArgs...)
	if _, err := runLXCTimeout(`stop`, time.Duration(timeout+15)*time.Second, args...); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `停止 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleRestart(w http.ResponseWriter, r *http.Request, name string) {
	timeout, timeoutArgs := stopArg(r)
	// 容器可能已经停止，忽略 stop 的 “not running” 报错后继续启动。
	_, _ = runLXCTimeout(`stop`, time.Duration(timeout+15)*time.Second, append([]string{`-n`, name}, timeoutArgs...)...)
	if _, err := runLXCTimeout(`start`, 60*time.Second, `-n`, name, `-d`); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `重启 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleKill(w http.ResponseWriter, name string) {
	if _, err := runLXCTimeout(`stop`, 30*time.Second, `-n`, name, `-k`); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `强制停止 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handlePause(w http.ResponseWriter, name string) {
	if _, err := runLXCTimeout(`freeze`, 20*time.Second, `-n`, name); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `冻结 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleUnpause(w http.ResponseWriter, name string) {
	if _, err := runLXCTimeout(`unfreeze`, 20*time.Second, `-n`, name); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `恢复 LXC 容器失败: `+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// renameTarget 解析重命名目标名。Docker Engine API 把新名称放在查询参数
// name 中（Moby 客户端即如此发送），JSON body 仅作为旧调用方式的兼容回退。
func renameTarget(r *http.Request) string {
	if v := strings.TrimSpace(r.URL.Query().Get(`name`)); strings.Compare(v, ``) != 0 {
		return v
	}
	if r.Body == nil {
		return ``
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return ``
	}
	return strings.TrimSpace(body.Name)
}

func handleRename(w http.ResponseWriter, r *http.Request, name string) {
	newName := renameTarget(r)
	if strings.Compare(newName, ``) == 0 {
		writeDockerError(w, http.StatusBadRequest, `新容器名不能为空`)
		return
	}
	// 桥端点可被本机进程直调，名称合法性与服务层同规则校验（纵深防御）。
	if !validContainerName(newName) {
		writeDockerError(w, http.StatusBadRequest,
			`新容器名不合法（字母数字开头，仅含字母数字 _ . -，最长 `+strconv.Itoa(containerNameMaxLen)+` 字符）`)
		return
	}
	// 重名提前拦截，引擎报错不直观（与服务层 RenameContainer 行为一致）。
	if exists, err := containerExists(newName); err == nil && exists {
		writeDockerError(w, http.StatusConflict, `容器名 `+newName+` 已被占用`)
		return
	}
	if _, err := runLXCTimeout(`copy`, 60*time.Second, `-n`, name, `-N`, newName, `-R`); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `重命名 LXC 容器失败: `+err.Error())
		return
	}
	// 名称可变、面板数字 ID 不变；映射迁移失败不回滚重命名，下次列表会重新补齐。
	_ = renameContainerID(name, newName)
	w.WriteHeader(http.StatusNoContent)
}

func handleRemove(w http.ResponseWriter, r *http.Request, name string) {
	args := []string{`-n`, name}
	if strings.Compare(r.URL.Query().Get(`force`), `1`) == 0 || strings.Compare(r.URL.Query().Get(`force`), `true`) == 0 {
		args = append(args, `-f`)
	}
	id, _ := containerID(name)
	if _, err := runLXCTimeout(`destroy`, 120*time.Second, args...); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `删除 LXC 容器失败: `+err.Error())
		return
	}
	// 删除容器后清理统一磁盘目录（rootfs 与附加磁盘都按容器 ID 存放）。
	diskRootCleanup(id)
	// 删除后释放名称映射，但自增水位不回退，避免 ID 复用。
	_ = releaseContainerID(name)
	w.WriteHeader(http.StatusNoContent)
}
