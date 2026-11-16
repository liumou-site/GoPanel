package docker

import (
	"sort"
	"testing"
)

// TestParseComposePorts 解析宿主机映射端口：只挑 TCP 固定映射，UDP / 随机 / 区间过滤掉。
func TestParseComposePorts(t *testing.T) {
	content := `
services:
  web:
    image: nginx
    ports:
      - "8080:80"
      - "443:443"
      - "53:53/udp"
      - "9000"
      - "3000-3005:3000-3005"
  app:
    image: app
    ports:
      - target: 12368
        published: 12368
        protocol: tcp
  db:
    image: mysql
    ports:
      - "127.0.0.1:3306:3306"
`
	got := parseComposePorts(content, map[string]string{})
	want := map[int]ComposePortLink{
		8080:  {Service: "web", HostPort: 8080, TargetPort: 80, Type: "http"},
		443:   {Service: "web", HostPort: 443, TargetPort: 443, Type: "https"},
		12368: {Service: "app", HostPort: 12368, TargetPort: 12368, Type: "http"},
		3306:  {Service: "db", HostPort: 3306, TargetPort: 3306, Type: "http"},
	}
	if len(got) != len(want) {
		t.Fatalf(`解析结果数量不符：%+v`, got)
	}
	ports := make([]int, 0, len(got))
	for _, l := range got {
		ports = append(ports, l.HostPort)
		w, ok := want[l.HostPort]
		if !ok {
			t.Errorf(`意外端口 %d`, l.HostPort)
			continue
		}
		if l != w {
			t.Errorf(`端口 %d：got %+v，want %+v`, l.HostPort, l, w)
		}
	}
	sort.Ints(ports)
}

// TestParseComposePortsEnv 变量插值后再解析（${SERVER_PORT:-12368}:12368）。
func TestParseComposePortsEnv(t *testing.T) {
	content := `
services:
  bastionhost:
    image: img
    ports:
      - "${SERVER_PORT:-12368}:12368"
`
	got := parseComposePorts(content, map[string]string{"SERVER_PORT": "22000"})
	if len(got) != 1 || got[0].HostPort != 22000 || got[0].TargetPort != 12368 {
		t.Fatalf(`.env 插值解析不符：%+v`, got)
	}
	// .env 未提供时回退默认值
	got = parseComposePorts(content, nil)
	if len(got) != 1 || got[0].HostPort != 12368 {
		t.Fatalf(`默认值回退不符：%+v`, got)
	}
}
