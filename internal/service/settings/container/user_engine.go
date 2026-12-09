// user_engine.go 用户级（非 root）Kiri / Podman 引擎的显式纳管。
//
// 现状：rootless Podman 天生可用；用户态 Kiri 能连但不能跑容器（需要 root
// 守护进程），扫描候选一律标受限。本文件提供「显式纳管」口子：用户在引擎
// 管理里选择已有系统用户并添加后，该端点被豁免受限规则，进入候选列表参与
// 多引擎聚合与写操作路由；能否真正跑容器由用户自行保证（面板不创建用户、
// 不代启引擎，添加前要求 socket 可连）。
//
// 持久化：KV system.docker_user_engines（与 system.docker_runtime 同型，
// 单独一个 key，避免把「默认引擎」与「多引擎列表」耦合在一个结构里）。
package container

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// userEnginesKVKey / userEnginesKVType 用户级引擎列表的 KV 存储。
const (
	userEnginesKVKey  = `system.docker_user_engines`
	userEnginesKVType = `system`
)

// userEnginesMax 单面板最多纳管的用户级引擎数（防止无限膨胀）。
const userEnginesMax = 16

var (
	userEnginesMu     sync.RWMutex
	userEnginesCache  settingsdata.UserEngines
	userEnginesLoaded bool
)

// ResetUserEnginesForTest 清空内存缓存（单测注入 KV 后调用）。
func ResetUserEnginesForTest() {
	userEnginesMu.Lock()
	defer userEnginesMu.Unlock()
	userEnginesCache = settingsdata.UserEngines{}
	userEnginesLoaded = false
}

// UserEnginesGet 读取显式纳管的用户级引擎列表（带内存缓存）。
func UserEnginesGet() settingsdata.UserEngines {
	userEnginesMu.RLock()
	if userEnginesLoaded {
		defer userEnginesMu.RUnlock()
		return userEnginesCache
	}
	userEnginesMu.RUnlock()

	userEnginesMu.Lock()
	defer userEnginesMu.Unlock()
	if userEnginesLoaded {
		return userEnginesCache
	}
	loaded := settingsdata.UserEngines{}
	if raw, ok, err := kvrepo.New().GetValue(userEnginesKVType, userEnginesKVKey); err == nil && ok {
		_ = parseUserEngines(raw, &loaded)
	}
	userEnginesCache = loaded
	userEnginesLoaded = true
	return userEnginesCache
}

// saveUserEnginesLocked 整体覆盖写入并刷新缓存（调用方必须已持有写锁）。
func saveUserEnginesLocked(list settingsdata.UserEngines) error {
	list.UpdatedAt = time.Now().Unix()
	data, err := marshalUserEngines(list)
	if err != nil {
		return err
	}
	if err := kvrepo.New().SetValue(userEnginesKVType, userEnginesKVKey, data, `json`); err != nil {
		return err
	}
	userEnginesCache = list
	userEnginesLoaded = true
	return nil
}

// BuildUserEngine 按引擎类型与系统用户推导端点（不落库、不探测）。
//
// 用户必须真实存在（os/user.Lookup）；端点按约定推导：
//   - kiri：unix://<home>/.kiri/run/docker.sock（用户态 daemon 的默认 socket）
//   - podman：unix:///run/user/<uid>/podman/podman.sock（rootless systemd socket）
func BuildUserEngine(kind, username string) (settingsdata.UserEngine, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	username = strings.TrimSpace(username)
	if strings.Compare(kind, settingsdata.KindKiri) != 0 && strings.Compare(kind, settingsdata.KindPodman) != 0 {
		return settingsdata.UserEngine{}, fmt.Errorf(`用户级引擎仅支持 kiri / podman，当前 %q`, kind)
	}
	if strings.Compare(username, ``) == 0 {
		return settingsdata.UserEngine{}, fmt.Errorf(`请选择系统用户`)
	}
	u, err := user.Lookup(username)
	if err != nil {
		return settingsdata.UserEngine{}, fmt.Errorf(`系统用户 %s 不存在（面板不负责创建用户）`, username)
	}
	var endpoint string
	switch kind {
	case settingsdata.KindKiri:
		endpoint = `unix://` + filepath.Join(u.HomeDir, `.kiri`, `run`, `docker.sock`)
	case settingsdata.KindPodman:
		endpoint = fmt.Sprintf(`unix:///run/user/%s/podman/podman.sock`, u.Uid)
	}
	endpoint, err = ValidateRuntimeEndpoint(endpoint)
	if err != nil {
		return settingsdata.UserEngine{}, fmt.Errorf(`推导出的引擎端点不合法: %v`, err)
	}
	return settingsdata.UserEngine{Kind: kind, Owner: username, Endpoint: endpoint}, nil
}

// SaveUserEngine 保存（新增或按端点覆盖）一个用户级引擎；超过上限拒绝。
//
// 并发互斥与归属校验都在锁内完成，避免「添加 / 移除并发时丢更新」。
func SaveUserEngine(engine settingsdata.UserEngine) error {
	if err := checkUserSocketOwner(engine); err != nil {
		return err
	}
	userEnginesMu.Lock()
	defer userEnginesMu.Unlock()
	list := userEnginesCache
	if !userEnginesLoaded {
		list = loadUserEnginesLocked()
	}
	replaced := false
	count := len(list.Engines)
	for i := range list.Engines {
		if strings.EqualFold(list.Engines[i].Endpoint, engine.Endpoint) {
			list.Engines[i] = engine
			replaced = true
			break
		}
	}
	if !replaced {
		if count >= userEnginesMax {
			return fmt.Errorf(`用户级引擎最多纳管 %d 个`, userEnginesMax)
		}
		list.Engines = append(list.Engines, engine)
	}
	return saveUserEnginesLocked(list)
}

// UserEngineRemove 按端点移除纳管条目；不存在时报错。
func UserEngineRemove(endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	userEnginesMu.Lock()
	defer userEnginesMu.Unlock()
	list := userEnginesCache
	if !userEnginesLoaded {
		list = loadUserEnginesLocked()
	}
	kept := make([]settingsdata.UserEngine, 0, len(list.Engines))
	found := false
	for _, item := range list.Engines {
		if strings.EqualFold(item.Endpoint, endpoint) {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return fmt.Errorf(`用户级引擎 %s 未纳管`, endpoint)
	}
	list.Engines = kept
	return saveUserEnginesLocked(list)
}

// loadUserEnginesLocked 无锁读 KV（调用方必须已持有 userEnginesMu 写锁）。
func loadUserEnginesLocked() settingsdata.UserEngines {
	loaded := settingsdata.UserEngines{}
	if raw, ok, err := kvrepo.New().GetValue(userEnginesKVType, userEnginesKVKey); err == nil && ok {
		_ = parseUserEngines(raw, &loaded)
	}
	userEnginesCache = loaded
	userEnginesLoaded = true
	return userEnginesCache
}

// checkUserSocketOwner socket 已存在时校验其属主恰为纳管用户。
//
// 目的：①把「管理员信任某用户」落到明确的对象上，防止端点被指到别的用户
// 或 root 的 socket；②收窄添加后 socket 被替换成他人 socket 的窗口
// （探测与保存之间的 TOCTOU，只能收窄不能消除——使用期仍可能被替换）。
// socket 不存在时跳过（随后的连通性探测会拒绝）；非 Linux / 取不到属主时
// 不做判定，交由连通性探测与管理员确认兜底。
func checkUserSocketOwner(engine settingsdata.UserEngine) error {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		return nil
	}
	path := strings.TrimPrefix(strings.TrimSpace(engine.Endpoint), `unix://`)
	if strings.Compare(path, ``) == 0 || !filepath.IsAbs(path) {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // socket 未创建：交给连通性探测报「引擎未运行」
		}
		return fmt.Errorf(`检查引擎 socket 失败: %v`, err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf(`引擎端点不是 socket 文件: %s`, path)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	owner, err := user.LookupId(fmt.Sprintf(`%d`, stat.Uid))
	if err != nil {
		return nil // uid 无对应用户名（罕见），交由连通性探测兜底
	}
	if strings.Compare(owner.Username, engine.Owner) != 0 {
		return fmt.Errorf(`引擎 socket 属主是 %s，与所选用户 %s 不一致，拒绝纳管；`+
			`请确认该用户已在自己的环境里启动引擎`, owner.Username, engine.Owner)
	}
	return nil
}

// IsManagedUserEngine 端点是否为显式纳管的用户级引擎（豁免受限规则用）。
func IsManagedUserEngine(endpoint string) bool {
	endpoint = strings.TrimSpace(endpoint)
	if strings.Compare(endpoint, ``) == 0 {
		return false
	}
	for _, item := range UserEnginesGet().Engines {
		if strings.EqualFold(item.Endpoint, endpoint) {
			return true
		}
	}
	return false
}

// parseUserEngines / marshalUserEngines KV 值的编解码。
func parseUserEngines(raw string, out *settingsdata.UserEngines) error {
	return json.Unmarshal([]byte(raw), out)
}

func marshalUserEngines(list settingsdata.UserEngines) (string, error) {
	data, err := json.Marshal(list)
	return string(data), err
}

// ListLoginUsers 列出宿主机可登录的系统用户（读 /etc/passwd，过滤
// nologin / false / 空 shell），供「选择已有用户」下拉使用；面板不创建用户。
func ListLoginUsers() []string {
	raw, err := os.ReadFile(`/etc/passwd`)
	if err != nil {
		return nil
	}
	users := make([]string, 0, 32)
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(strings.TrimSpace(line), `:`)
		if len(fields) < 7 {
			continue
		}
		shell := strings.TrimSpace(fields[6])
		if strings.Compare(shell, ``) == 0 || strings.HasSuffix(shell, `nologin`) || strings.HasSuffix(shell, `false`) {
			continue
		}
		users = append(users, fields[0])
	}
	sort.Strings(users)
	return users
}
