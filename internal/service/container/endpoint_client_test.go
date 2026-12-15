// endpoint_client_test.go 容器归属引擎解析：数据库等模块按容器名操作时，
// 必须命中容器真正所在的引擎，而不是当前默认引擎。
package container

import (
	"net/http"
	"strings"
	"testing"
)

func TestResolveContainerTargetPicksOwningEngine(t *testing.T) {
	first := newFakeEngine(t)
	second := newFakeEngineNoLeakCheck(t)
	inspect := sampleContainerInspect(t)
	inspect.ID = `valkey-container-id`
	second.handleJSON(`GET`, `/containers/valkey/json`, http.StatusOK, inspect)

	firstEndpoint := `unix://` + first.sock
	secondEndpoint := `unix://` + second.sock
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: firstEndpoint, Kind: `lxc`},
		{Endpoint: secondEndpoint, Kind: `docker`},
	})()

	target, err := ResolveContainerTarget(`valkey`)
	if err != nil {
		t.Fatalf(`解析容器归属失败：%v`, err)
	}
	if strings.Compare(target.Endpoint, secondEndpoint) != 0 || strings.Compare(target.Kind, `docker`) != 0 {
		t.Fatalf(`应命中 Docker 端点，实际 %+v`, target)
	}
	if got := endpointForContainer(`valkey`); strings.Compare(got, secondEndpoint) != 0 {
		t.Fatalf(`归属索引应记录 Docker 端点，实际 %q`, got)
	}
	if got := endpointForContainer(`valkey-container-id`); strings.Compare(got, secondEndpoint) != 0 {
		t.Fatalf(`容器 ID 也应记录归属端点，实际 %q`, got)
	}
}

func TestResolveContainerTargetRejectsAmbiguousName(t *testing.T) {
	resetContainerEndpointIndex()
	first := newFakeEngine(t)
	second := newFakeEngineNoLeakCheck(t)
	firstInspect := sampleContainerInspect(t)
	firstInspect.ID = `first-id`
	secondInspect := sampleContainerInspect(t)
	secondInspect.ID = `second-id`
	first.handleJSON(`GET`, `/containers/valkey/json`, http.StatusOK, firstInspect)
	second.handleJSON(`GET`, `/containers/valkey/json`, http.StatusOK, secondInspect)
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`},
	})()
	if _, err := ResolveContainerTarget(`valkey`); err == nil {
		t.Fatal(`同名容器跨引擎应返回歧义错误`)
	}
	if got := endpointForContainer(`valkey`); strings.Compare(got, ``) != 0 {
		t.Fatalf(`歧义结果不应写入归属索引，实际 %q`, got)
	}
}

func TestResolveContainerTargetReportsMissing(t *testing.T) {
	first := newFakeEngine(t)
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`},
		{Endpoint: `unix:///tmp/gopanel-missing-engine.sock`, Kind: `podman`},
	})()
	if _, err := ResolveContainerTarget(`missing`); err == nil {
		t.Fatal(`不存在的容器应返回错误`)
	}
}
