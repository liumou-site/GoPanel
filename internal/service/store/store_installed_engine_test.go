package service

import (
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

func TestFillInstalledEnginesFromProjectsMatchesComposePath(t *testing.T) {
	views := []*storedata.InstalledView{
		{Ident: `app-a`, Type: StoreTypeDocker, WorkDirAbs: `/opt/gopanel/data/store/repo/app-a`},
		{Ident: `app-b`, Type: StoreTypeDocker, WorkDirAbs: `/opt/gopanel/data/store/repo/app-b`},
	}
	projects := []containersvc.ComposeItem{
		{
			Name: `app-a`, Engine: `podman`, Owner: `alice`, Endpoint: `/run/user/1000/podman/podman.sock`,
			ConfigFiles: []string{`/opt/gopanel/data/store/repo/app-a/compose.yaml`},
		},
		{
			Name: `other`, Engine: `kiri`, Endpoint: `unix:///run/kiri.sock`,
			ConfigFiles: []string{`/opt/gopanel/data/store/repo/app-b/./compose.yaml`},
		},
	}
	unmatched := fillInstalledEnginesFromProjects(views, projects)
	if len(unmatched) != 0 {
		t.Fatalf(`应全部匹配 compose 项目，未匹配数 %d`, len(unmatched))
	}
	if views[0].Engine != `podman` || views[0].EngineOwner != `alice` || views[0].EngineEndpoint != `/run/user/1000/podman/podman.sock` {
		t.Fatalf(`app-a 引擎解析错误: %+v`, views[0])
	}
	if views[1].Engine != `kiri` || views[1].EngineOwner != `` || views[1].EngineEndpoint != `unix:///run/kiri.sock` {
		t.Fatalf(`app-b 引擎解析错误: %+v`, views[1])
	}
}

func TestFillInstalledEnginesFromProjectsFallsBackToUniqueName(t *testing.T) {
	views := []*storedata.InstalledView{
		{Ident: `dns-go`, Type: StoreTypeDocker, WorkDirAbs: `/opt/gopanel/data/store/repo/dns-go`},
		{Ident: `dup`, Type: StoreTypeDocker, WorkDirAbs: `/opt/gopanel/data/store/repo/dup`},
		{Ident: `missing`, Type: StoreTypeDocker, WorkDirAbs: `/opt/gopanel/data/store/repo/missing`},
	}
	projects := []containersvc.ComposeItem{
		{Name: `dns-go`, Engine: `docker`, Endpoint: `unix:///var/run/docker.sock`},
		{Name: `dup`, Engine: `docker`, Endpoint: `unix:///var/run/docker.sock`},
		{Name: `dup`, Engine: `podman`, Endpoint: `unix:///run/podman.sock`},
	}
	unmatched := fillInstalledEnginesFromProjects(views, projects)
	if views[0].Engine != `docker` || views[0].EngineEndpoint != `unix:///var/run/docker.sock` {
		t.Fatalf(`按唯一项目名兜底解析错误: %+v`, views[0])
	}
	if views[1].Engine != `` || views[1].EngineEndpoint != `` {
		t.Fatalf(`同名项目不应误匹配引擎: %+v`, views[1])
	}
	if len(unmatched) != 2 || unmatched[0] != views[1] || unmatched[1] != views[2] {
		t.Fatalf(`未匹配列表错误: %+v`, unmatched)
	}
}

func TestPendingInstalledEngineViewsSkipsNonContainerAndResolved(t *testing.T) {
	views := []*storedata.InstalledView{
		nil,
		{Ident: `binary`, Type: StoreTypeBinary},
		{Ident: `package`, Type: StoreTypePackage},
		{Ident: `done`, Type: StoreTypeDocker, Engine: `docker`},
		{Ident: `legacy`, Type: ``, WorkDirAbs: `/tmp/legacy`},
	}
	pending := pendingInstalledEngineViews(views)
	if len(pending) != 1 || pending[0].Ident != `legacy` {
		t.Fatalf(`待解析视图错误: %+v`, pending)
	}
}
