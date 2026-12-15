// 商店 Docker 应用的引擎门禁：LXC 没有 Docker API 语义，必须在服务端拒绝。
package service

import (
	"os"
	"path/filepath"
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

func TestKiriDNSHostPortConflictAt(t *testing.T) {
	tests := []struct {
		name string
		udp  string
		udp6 string
		want bool
	}{
		{name: `IPv4 通配监听`, udp: `1: 00000000:0035 0000000000000000:00000000 0 0 0 0 0 0 0 0`, want: true},
		{name: `IPv6 通配监听`, udp6: `1: 00000000000000000000000000000000:0035 00000000000000000000000000000000:00000000 0 0 0 0 0 0 0 0`, want: true},
		{name: `具体 IP 监听不冲突`, udp: `1: 3500007F:0035 0000000000000000:00000000 0 0 0 0 0 0 0 0`, want: false},
		{name: `非 53 端口不冲突`, udp: `1: 00000000:0036 0000000000000000:00000000 0 0 0 0 0 0 0 0`, want: false},
		{name: `无 53 监听`, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			netDir := filepath.Join(root, `net`)
			if err := os.MkdirAll(netDir, 0o755); err != nil {
				t.Fatalf(`创建临时 net 目录失败: %v`, err)
			}
			if strings.Compare(tt.udp, ``) != 0 {
				if err := os.WriteFile(filepath.Join(netDir, `udp`), []byte(tt.udp+"\n"), 0o600); err != nil {
					t.Fatalf(`写入临时 udp 文件失败: %v`, err)
				}
			}
			if strings.Compare(tt.udp6, ``) != 0 {
				if err := os.WriteFile(filepath.Join(netDir, `udp6`), []byte(tt.udp6+"\n"), 0o600); err != nil {
					t.Fatalf(`写入临时 udp6 文件失败: %v`, err)
				}
			}
			got, err := kiriDNSHostPortConflictAt(root)
			if err != nil {
				t.Fatalf(`kiriDNSHostPortConflictAt() error = %v`, err)
			}
			if got != tt.want {
				t.Fatalf(`kiriDNSHostPortConflictAt() = %v, want %v`, got, tt.want)
			}
		})
	}
}
