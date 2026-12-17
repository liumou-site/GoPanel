package lxcapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"github.com/moby/moby/api/types/container"
)

func resetLXCPathForTest() {
	pathOnce = sync.Once{}
	pathVal = ``
}

func setupFakeLXC(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	binDir := filepath.Join(root, `bin`)
	lxcDir := filepath.Join(root, `lxc`)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lxcDir, `alpha`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lxcDir, `beta`), 0o755); err != nil {
		t.Fatal(err)
	}
	alphaConfig := `lxc.uts.name = alpha
lxc.rootfs.path = dir:` + filepath.Join(lxcDir, `alpha`, `rootfs`) + `
lxc.net.0.type = veth
lxc.net.0.link = lxcbr0
lxc.template = alpine
lxc.mount.entry = /host/data data none bind,create=dir 0 0
lxc.cgroup2.memory.max = 536870912
`
	betaConfig := `lxc.uts.name = beta
lxc.rootfs.path = dir:` + filepath.Join(lxcDir, `beta`, `rootfs`) + `
lxc.net.0.type = empty
`
	if err := os.WriteFile(filepath.Join(lxcDir, `alpha`, `config`), []byte(alphaConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lxcDir, `beta`, `config`), []byte(betaConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
action=$(basename "$0")
name=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-n" ]; then name="$a"; fi
  prev="$a"
done
case "$action" in
lxc-ls)
  case " $* " in
    *" --running "*) [ -n "$name" ] || echo alpha ;;
    *" --frozen "*) ;;
    *) printf 'alpha\nbeta\n' ;;
  esac
  ;;
lxc-info)
  case " $* " in
    *" -S "*) [ "$name" = "alpha" ] && printf 'CPU use: 1.25 seconds\nMemory use: 22.00 MiB\nMemory limit: 512.00 MiB\n' ;;
    *" -s "*) if [ "$name" = "alpha" ]; then echo 'State: RUNNING'; else echo 'State: STOPPED'; fi ;;
    *" -p "*) [ "$name" = "alpha" ] && echo 'PID: 1234' ;;
    *" -i "*) [ "$name" = "alpha" ] && echo 'IP: 10.0.3.15' ;;
  esac
  ;;
lxc-attach)
  echo "hello-from-lxc"
  ;;
*)
  if [ -n "$FAKE_LXC_LOG" ]; then echo "$action $*" >> "$FAKE_LXC_LOG"; fi
  ;;
esac
`
	for _, name := range []string{`lxc-ls`, `lxc-info`, `lxc-start`, `lxc-stop`, `lxc-attach`, `lxc-destroy`, `lxc-copy`, `lxc-freeze`, `lxc-unfreeze`} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(`LXC_PATH`, lxcDir)
	t.Setenv(`PATH`, binDir+string(os.PathListSeparator)+os.Getenv(`PATH`))
	t.Setenv(`FAKE_LXC_LOG`, filepath.Join(root, `calls.log`))
	resetLXCPathForTest()
	t.Cleanup(resetLXCPathForTest)
	return root
}

func doRequest(t *testing.T, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if strings.Compare(body, ``) != 0 {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	rr := httptest.NewRecorder()
	handle(rr, req)
	return rr
}

func TestLXCContainerListAndInspect(t *testing.T) {
	setupFakeLXC(t)
	rr := doRequest(t, http.MethodGet, `/containers/json?all=1`, ``)
	if rr.Code != http.StatusOK {
		t.Fatalf(`列表状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	var items []container.Summary
	if err := json.Unmarshal(rr.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf(`应列出 2 个 LXC 容器，实际 %+v`, items)
	}
	if strings.Compare(items[0].Names[0], `/alpha`) != 0 || strings.Compare(string(items[0].State), string(container.StateRunning)) != 0 {
		t.Fatalf(`alpha 列表项不正确: %+v`, items[0])
	}
	if strings.Compare(string(items[1].State), string(container.StateExited)) != 0 {
		t.Fatalf(`beta 应为 exited: %+v`, items[1])
	}
	if len(items[0].Mounts) != 1 || strings.Compare(items[0].Mounts[0].Destination, `data`) != 0 ||
		strings.Compare(items[0].Mounts[0].Source, `/host/data`) != 0 {
		t.Fatalf(`bind mount 未解析: %+v`, items[0].Mounts)
	}
}

func TestLXCContainerInspectAndStats(t *testing.T) {
	setupFakeLXC(t)
	rr := doRequest(t, http.MethodGet, `/containers/alpha/json`, ``)
	if rr.Code != http.StatusOK {
		t.Fatalf(`inspect 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	var inspect container.InspectResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &inspect); err != nil {
		t.Fatal(err)
	}
	if inspect.State == nil || inspect.State.Pid != 1234 || !inspect.State.Running {
		t.Fatalf(`inspect state 不正确: %+v`, inspect.State)
	}
	if inspect.Config == nil || strings.Compare(inspect.Config.Image, `alpine`) != 0 {
		t.Fatalf(`inspect image 不正确: %+v`, inspect.Config)
	}
	wantDiskDir := filepath.Join(os.Getenv(`LXC_PATH`), `alpha`)
	if got := inspect.Config.Labels[containerdata.LabelLXCDiskDir]; strings.Compare(got, wantDiskDir) != 0 {
		t.Fatalf(`inspect 磁盘路径不正确: %q, want %q`, got, wantDiskDir)
	}
	if inspect.NetworkSettings == nil || inspect.NetworkSettings.Networks[`lxcbr0`] == nil {
		t.Fatalf(`网络未解析: %+v`, inspect.NetworkSettings)
	}

	rr = doRequest(t, http.MethodGet, `/containers/alpha/stats`, ``)
	if rr.Code != http.StatusOK {
		t.Fatalf(`stats 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	var stats container.StatsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.MemoryStats.Usage == 0 || stats.MemoryStats.Limit == 0 {
		t.Fatalf(`stats 内存未解析: %+v`, stats.MemoryStats)
	}
}

func TestLXCContainerLifecycle(t *testing.T) {
	root := setupFakeLXC(t)
	rr := doRequest(t, http.MethodPost, `/containers/beta/start`, ``)
	if rr.Code != http.StatusNoContent {
		t.Fatalf(`start 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	rr = doRequest(t, http.MethodPost, `/containers/alpha/stop?t=3`, ``)
	if rr.Code != http.StatusNoContent {
		t.Fatalf(`stop 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	rr = doRequest(t, http.MethodPost, `/containers/alpha/rename?name=gamma`, ``)
	if rr.Code != http.StatusNoContent {
		t.Fatalf(`rename 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	rr = doRequest(t, http.MethodDelete, `/containers/beta?force=1`, ``)
	if rr.Code != http.StatusNoContent {
		t.Fatalf(`remove 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	logBytes, err := os.ReadFile(filepath.Join(root, `calls.log`))
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logBytes)
	for _, want := range []string{`lxc-start -P`, `lxc-stop -P`, `lxc-destroy -P`} {
		if !strings.Contains(logText, want) {
			t.Fatalf(`调用日志缺少 %q: %s`, want, logText)
		}
	}
}

func TestLXCExecCreateAndUnsupported(t *testing.T) {
	setupFakeLXC(t)
	rr := doRequest(t, http.MethodPost, `/containers/alpha/exec`, `{"Cmd":["echo","hi"],"Tty":false}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf(`exec create 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	var created map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || strings.Compare(created[`Id`], ``) == 0 {
		t.Fatalf(`exec create 响应不正确: %s`, rr.Body.String())
	}
	execMu.Lock()
	spec, ok := execIDs[created[`Id`]]
	execMu.Unlock()
	if !ok || len(spec.cmd) != 2 || strings.Compare(spec.cmd[0], `echo`) != 0 {
		t.Fatalf(`exec 命令未保存: %+v`, spec)
	}
	rr = doRequest(t, http.MethodPost, `/containers/create`, `{}`)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf(`LXC 创建容器应返回 501，实际 %d`, rr.Code)
	}
	rr = doRequest(t, http.MethodGet, `/images/json`, ``)
	if rr.Code != http.StatusOK || strings.Compare(strings.TrimSpace(rr.Body.String()), `[]`) != 0 {
		t.Fatalf(`LXC 镜像列表应为空数组，实际 %d %s`, rr.Code, rr.Body.String())
	}
}

// TestLXCInspectUnknownContainerReturns404 未知名称必须 404，供多引擎按名称定位时跳过 LXC。
func TestLXCInspectUnknownContainerReturns404(t *testing.T) {
	setupFakeLXC(t)
	rr := doRequest(t, http.MethodGet, `/containers/gp-egress-podman/json`, ``)
	if rr.Code != http.StatusNotFound {
		t.Fatalf(`未知容器 inspect 状态码 = %d, body=%s`, rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `No such container`) {
		t.Fatalf(`未知容器错误信息不正确: %s`, rr.Body.String())
	}
}
