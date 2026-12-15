// 商店 Docker 应用的引擎门禁：LXC 没有 Docker API 语义，必须在服务端拒绝。
package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckStoreDockerEngineRejectsLXC(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///run/gopanel/lxc.sock`)
	err := checkStoreDockerEngine()
	if err == nil {
		t.Fatalf(`LXC 不应通过 Docker 应用引擎门禁`)
	}
	if !strings.Contains(err.Error(), `lxc`) {
		t.Fatalf(`错误信息应指出 lxc，实际 %v`, err)
	}
	if !strings.Contains(err.Error(), `不支持 Docker Compose 应用`) {
		t.Fatalf(`错误信息应说明不支持 Compose，实际 %v`, err)
	}
}

func TestStoreDockerArgsRoutesToSelectedEngine(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///run/kiri/docker.sock`)
	got := storeDockerArgs(`compose`, `up`, `-d`)
	want := []string{`--host`, `unix:///run/kiri/docker.sock`, `compose`, `up`, `-d`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("storeDockerArgs() = %v, want %v", got, want)
	}
}
