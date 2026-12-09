// netvol_crud_test.go 网络 / 卷写操作经伪引擎的单测（成功端点 + 参数校验 + 错误透传）。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// TestNetworkCRUD 网络创建 / 删除 / 接入 / 断开打到正确端点。
func TestNetworkCRUD(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`POST`, `/networks/create`, http.StatusOK,
		network.CreateResponse{ID: `n1`, Warning: `warn-1`})
	f.handle(`DELETE`, `/networks/n1`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	f.handle(`POST`, `/networks/n1/connect`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	f.handle(`POST`, `/networks/n1/disconnect`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	s := &Service{}
	stubCollect(s)

	// 创建
	res, err := s.CreateNetwork(&NetworkCreateInput{Name: `test-net`, Driver: `bridge`})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("CreateNetwork 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("创建成功时不应返回 nil 数据")
	}
	if strings.Compare(res.ID, `n1`) != 0 || strings.Compare(res.Name, `test-net`) != 0 || len(res.Warning) != 1 {
		t.Errorf("创建结果 = %+v", res)
	}
	if last := f.lastRequest(); strings.Compare(last.Path, `/networks/create`) != 0 || strings.Compare(last.Method, http.MethodPost) != 0 {
		t.Errorf("创建请求 = %s %s", last.Method, last.Path)
	}

	// 删除 / 接入 / 断开
	if err = s.RemoveNetwork(`n1`); err != nil {
		t.Fatalf("RemoveNetwork 不应报错: %v", err)
	}
	if err = s.ConnectNetwork(`n1`, &NetworkConnectInput{Container: `c1`, Aliases: []string{`web`}}); err != nil {
		t.Fatalf("ConnectNetwork 不应报错: %v", err)
	}
	if err = s.DisconnectNetwork(`n1`, `c1`, true); err != nil {
		t.Fatalf("DisconnectNetwork 不应报错: %v", err)
	}
	var sawDelete, sawConnect, sawDisconnect bool
	for _, r := range f.recorded() {
		switch {
		case strings.Compare(r.Method, http.MethodDelete) == 0 && strings.Compare(r.Path, `/networks/n1`) == 0:
			sawDelete = true
		case strings.Compare(r.Method, http.MethodPost) == 0 && strings.Compare(r.Path, `/networks/n1/connect`) == 0:
			sawConnect = true
		case strings.Compare(r.Method, http.MethodPost) == 0 && strings.Compare(r.Path, `/networks/n1/disconnect`) == 0:
			sawDisconnect = true
		}
	}
	if !sawDelete || !sawConnect || !sawDisconnect {
		t.Errorf("端点命中不全: delete=%v connect=%v disconnect=%v", sawDelete, sawConnect, sawDisconnect)
	}
}

// TestNetworkParamsMissing 缺参在访问引擎前被拒绝。
func TestNetworkParamsMissing(t *testing.T) {
	f := newFakeEngine(t)
	s := &Service{}

	if err := s.RemoveNetwork(``); err == nil || !strings.Contains(err.Error(), `网络不能为空`) {
		t.Errorf("空网络应报错，实际 %v", err)
	}
	if err := s.ConnectNetwork(`n1`, &NetworkConnectInput{}); err == nil ||
		!strings.Contains(err.Error(), `容器不能为空`) {
		t.Errorf("缺容器应报错，实际 %v", err)
	}
	if err := s.ConnectNetwork(``, &NetworkConnectInput{Container: `c1`}); err == nil {
		t.Error("空网络应报错")
	}
	if err := s.DisconnectNetwork(`n1`, ``, false); err == nil ||
		!strings.Contains(err.Error(), `容器不能为空`) {
		t.Errorf("缺容器应报错，实际 %v", err)
	}
	if got := f.recorded(); len(got) != 0 {
		t.Errorf("缺参不应访问引擎，实际 %v", got)
	}
}

// TestRemoveNetworkEngineError 引擎拒绝（如网络不存在）时错误透传。
func TestRemoveNetworkEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`DELETE`, `/networks/gone`, http.StatusNotFound,
		map[string]string{`message`: `network gone not found`})
	s := &Service{}
	stubCollect(s)

	if err := s.RemoveNetwork(`gone`); err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
}

// TestCreateVolume 创建卷：重名前置校验 404 → 创建成功，字段映射正确。
func TestCreateVolume(t *testing.T) {
	f := newFakeEngine(t)
	// 重名校验：卷不存在（404）
	f.handleJSON(`GET`, `/volumes/data`, http.StatusNotFound,
		map[string]string{`message`: `No such volume: data`})
	f.handleJSON(`POST`, `/volumes/create`, http.StatusCreated,
		volume.Volume{Name: `data`, Driver: `local`, Mountpoint: `/var/lib/docker/volumes/data/_data`})
	s := &Service{}
	stubCollect(s)

	res, err := s.CreateVolume(&VolumeCreateInput{Name: `data`})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("CreateVolume 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("创建成功时不应返回 nil 数据")
	}
	if strings.Compare(res.Name, `data`) != 0 || strings.Compare(res.Driver, `local`) != 0 ||
		strings.Compare(res.Mountpoint, `/var/lib/docker/volumes/data/_data`) != 0 {
		t.Errorf("创建结果 = %+v", res)
	}
	sawInspect, sawCreate := false, false
	for _, r := range f.recorded() {
		switch {
		case strings.Compare(r.Method, http.MethodGet) == 0 && strings.Compare(r.Path, `/volumes/data`) == 0:
			sawInspect = true
		case strings.Compare(r.Method, http.MethodPost) == 0 && strings.Compare(r.Path, `/volumes/create`) == 0:
			sawCreate = true
		}
	}
	if !sawInspect || !sawCreate {
		t.Errorf("端点命中不全: inspect=%v create=%v", sawInspect, sawCreate)
	}
}

// TestCreateVolumeConflict 重名卷被前置校验拦下（不发起创建）。
func TestCreateVolumeConflict(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes/data`, http.StatusOK,
		volume.Volume{Name: `data`, Driver: `local`})
	s := &Service{}
	stubCollect(s)

	res, err := s.CreateVolume(&VolumeCreateInput{Name: `data`})
	if err == nil {
		t.Fatal("重名应报错")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
	if !strings.Contains(err.Error(), `已存在`) {
		t.Errorf("错误应说明重名，实际 %v", err)
	}
	for _, r := range f.recorded() {
		if strings.Compare(r.Path, `/volumes/create`) == 0 {
			t.Error("重名时不应发起创建")
		}
	}
}

// TestRemoveVolume 删除卷（force 透传），缺参与引擎错误分别报错。
func TestRemoveVolume(t *testing.T) {
	f := newFakeEngine(t)
	f.handle(`DELETE`, `/volumes/data`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	f.handleJSON(`DELETE`, `/volumes/gone`, http.StatusNotFound,
		map[string]string{`message`: `No such volume: gone`})
	s := &Service{}
	stubCollect(s)

	if err := s.RemoveVolume(`data`, true); err != nil {
		t.Fatalf("RemoveVolume 不应报错: %v", err)
	}
	if last := f.lastRequest(); !strings.Contains(last.RawQuery, `force`) {
		t.Errorf("force 应透传给引擎，query = %q", last.RawQuery)
	}
	if err := s.RemoveVolume(``, true); err == nil {
		t.Error("空卷名应报错")
	}
	if err := s.RemoveVolume(`gone`, false); err == nil {
		t.Error("引擎报错时应返回错误")
	}
}
