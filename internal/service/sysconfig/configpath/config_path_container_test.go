// config_path_container_test.go 容器形态路径探测的单测（注入容器列表，不依赖真实环境）。
package configpath

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	servicemgr "cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// mount 构造 bind 挂载点
func mount(source, destination string) container.MountPoint {
	return container.MountPoint{Type: `bind`, Source: source, Destination: destination, RW: true}
}

// injectContainer 注入容器列表并清空探测缓存（测试结束恢复）
func injectContainer(t *testing.T, items []container.Summary) {
	t.Helper()
	servicemgr.Svc.SetListFn(func() []container.Summary { return items })
	t.Cleanup(func() {
		servicemgr.Svc.SetListFn(nil)
		resetContainerProbeCache()
	})
	resetContainerProbeCache()
}

// TestContainerDetectPath 模拟 1Panel 形态的 OpenResty 容器：主配置按单文件挂载、
// 站点目录 conf.d / html 按目录分别挂载 —— 各路径应映射到宿主机挂载源。
func TestContainerDetectPath(t *testing.T) {
	base := t.TempDir()
	confDir := filepath.Join(base, `apps`, `openresty`, `conf`)
	siteDir := filepath.Join(base, `www`, `conf.d`)
	htmlDir := filepath.Join(base, `apps`, `openresty`, `root`)
	for _, dir := range []string{confDir, siteDir, htmlDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	injectContainer(t, []container.Summary{{
		ID:    `c1`,
		Names: []string{`/1panel-openresty`},
		Image: `1panel/openresty:1.31.1`,
		State: `running`,
		Mounts: []container.MountPoint{
			mount(filepath.Join(confDir, `nginx.conf`), `/usr/local/openresty/nginx/conf/nginx.conf`),
			mount(siteDir, `/usr/local/openresty/nginx/conf/conf.d`),
			mount(htmlDir, `/usr/share/nginx/html`),
		},
	}})

	got, ok := DetectPath(ServerKindOpenResty, PathKindConfig)
	if !ok || strings.Compare(got, confDir) != 0 {
		t.Fatalf("配置目录应映射为主配置所在目录 %s，实际 %s（ok=%v）", confDir, got, ok)
	}
	got, ok = DetectPath(ServerKindOpenResty, PathKindHTML)
	if !ok || strings.Compare(got, htmlDir) != 0 {
		t.Fatalf("站点目录应映射为 html 挂载源 %s，实际 %s（ok=%v）", htmlDir, got, ok)
	}
}

// TestContainerDetectWinsOverHost 容器运行时容器映射优先于原生候选：
// 原生候选可能属于宿主机另一套同名服务（如宿主机 nginx 的 /etc/nginx 对
// openresty 容器是错误目标）。用「存在同目录布局的原生路径目录」模拟误命中源。
func TestContainerDetectWinsOverHost(t *testing.T) {
	base := t.TempDir()
	hostConf := filepath.Join(base, `etc`, `nginx`) // 存在的原生候选形态
	siteDir := filepath.Join(base, `www`, `conf.d`)
	confDir := filepath.Join(base, `apps`, `openresty`, `conf`)
	for _, dir := range []string{hostConf, siteDir, confDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	injectContainer(t, []container.Summary{{
		ID:    `c1`,
		Names: []string{`/openresty`},
		Image: `openresty/openresty`,
		State: `running`,
		Mounts: []container.MountPoint{
			mount(filepath.Join(confDir, `nginx.conf`), `/usr/local/openresty/nginx/conf/nginx.conf`),
			mount(siteDir, `/usr/local/openresty/nginx/conf/conf.d`),
		},
	}})
	// 直接断言容器候选排在原生候选之前且命中（原生候选在此用例中不可控，
	// 这里验证 containerDirCandidates 的首位是容器映射路径）
	cands := containerDirCandidates(ServerKindOpenResty, PathKindConfig)
	if len(cands) == 0 || strings.Compare(cands[0], confDir) != 0 {
		t.Fatalf("容器候选首位应为主配置映射目录 %s，实际 %v", confDir, cands)
	}
}

// TestContainerProbeStoppedFollowsMode 已停止容器：是否判定为容器形态由
// servicemgr 统一裁决（本机已有原生安装时原生优先，否则按容器）——
// 这里注入已停止容器，断言探测候选与 servicemgr 的运行方式判定一致，
// 保证「站点设置」与「服务管理」看到的是同一个实例。
//
// 判定口径必须用 StatusWithSelection（容器感知）：probeContainerDirs 走的正是它。
// 误用 Status()（nativeStatusOfEntry，RunMode 恒为 ModeNative）会得到本机原生形态，
// 与容器候选天然矛盾——CI 上无 systemd 时该断言必挂。
func TestContainerProbeStoppedFollowsMode(t *testing.T) {
	base := t.TempDir()
	siteDir := filepath.Join(base, `www`, `conf.d`)
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	injectContainer(t, []container.Summary{{
		ID:    `c2`,
		Names: []string{`/openresty-stopped`},
		Image: `openresty/openresty`,
		State: `exited`,
		Mounts: []container.MountPoint{
			mount(siteDir, `/usr/local/openresty/nginx/conf/conf.d`),
		},
	}})
	st := servicemgr.Svc.StatusWithSelection(ServerKindOpenResty, ``)
	cands := containerDirCandidates(ServerKindOpenResty, PathKindConfig)
	inContainer := st != nil && strings.Compare(st.RunMode, servicemgrdata.ModeDocker) == 0
	if inContainer && len(cands) == 0 {
		t.Fatal("servicemgr 判定容器形态时应有容器候选")
	}
	if !inContainer && len(cands) != 0 {
		t.Fatalf("servicemgr 判定原生形态时不应有容器候选，实际 %v", cands)
	}
	if inContainer && (len(cands) != 1 || strings.Compare(cands[0], siteDir) != 0) {
		t.Fatalf("站点目录映射应进入候选 %s，实际 %v", siteDir, cands)
	}
}

// TestContainerProbeAbsentNativeInstall 未注入任何容器（原生环境）：
// 不产生容器候选，DetectPath 走原生候选 / 默认值。
func TestContainerProbeAbsentNativeInstall(t *testing.T) {
	injectContainer(t, nil)
	if cands := containerDirCandidates(ServerKindOpenResty, PathKindConfig); len(cands) != 0 {
		t.Fatalf("无容器时不应产生容器候选，实际 %v", cands)
	}
}

// TestMountToHostSubPath 子路径拼接：挂载点下的更深层路径按前缀映射
func TestMountToHostSubPath(t *testing.T) {
	mounts := []servicemgrdata.MountInfo{
		{Type: `bind`, Source: `/host/www`, Destination: `/www`},
		{Type: `bind`, Source: `/host/apps/conf/nginx.conf`, Destination: `/usr/local/openresty/nginx/conf/nginx.conf`},
	}
	if got := mountToHost(mounts, `/www/sites/a/index`); strings.Compare(got, `/host/www/sites/a/index`) != 0 {
		t.Fatalf("子路径应按前缀拼接，实际 %s", got)
	}
	if got := mountToHost(mounts, `/usr/local/openresty/nginx/conf/nginx.conf`); strings.Compare(got, `/host/apps/conf/nginx.conf`) != 0 {
		t.Fatalf("单文件挂载应映射到源文件，实际 %s", got)
	}
	if got := mountToHost(mounts, `/etc/nginx`); strings.Compare(got, ``) != 0 {
		t.Fatalf("无挂载覆盖应返回空，实际 %s", got)
	}
}
