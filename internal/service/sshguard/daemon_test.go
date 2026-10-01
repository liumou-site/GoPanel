// daemon_test.go 守护模式判定与启动参数解析的单元测试。
package sshguard

import "testing"

func TestDaemonRequested(t *testing.T) {
	cases := []struct {
		name string
		exe  string
		args []string
		want bool
	}{
		{name: `可执行文件名为ssh-guardian`, exe: `/usr/sbin/ssh-guardian`, want: true},
		{name: `守护单元裸-port参数`, exe: `/usr/local/gopanel/GoPanel`, args: []string{`-port`, `22`, `-lang`, `zh`}, want: true},
		{name: `面板常规启动`, exe: `/usr/local/gopanel/GoPanel`, args: []string{}, want: false},
		{name: `面板配置参数`, exe: `/usr/local/gopanel/GoPanel`, args: []string{`-c=/etc/gopanel/config.toml`}, want: false},
		{name: `面板旧版裸-p不误伤`, exe: `/usr/bin/gopanel`, args: []string{`-p`, `12395`}, want: false},
		{name: `等号形式的port不误伤`, exe: `/usr/bin/gopanel`, args: []string{`-port=12395`}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := daemonRequested(tc.exe, tc.args); got != tc.want {
				t.Fatalf(`daemonRequested(%q, %v) = %v, 期望 %v`, tc.exe, tc.args, got, tc.want)
			}
		})
	}
}

func TestParseDaemonArgs(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		wantPort  int
		wantChina bool
	}{
		{name: `空参数取默认`, args: nil, wantPort: 22, wantChina: true},
		{name: `守护单元典型参数`, args: []string{`-port`, `2222`, `-lang`, `zh`}, wantPort: 2222, wantChina: true},
		{name: `英文语言`, args: []string{`-port`, `22`, `-lang`, `en`}, wantPort: 22, wantChina: false},
		{name: `非法端口回退默认`, args: []string{`-port`, `abc`}, wantPort: 22, wantChina: true},
		{name: `越界端口回退默认`, args: []string{`-port`, `70000`}, wantPort: 22, wantChina: true},
		{name: `port缺值回退默认`, args: []string{`-port`}, wantPort: 22, wantChina: true},
		{name: `未知参数忽略`, args: []string{`-foo`, `bar`, `-lang`, `zh`}, wantPort: 22, wantChina: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			port, china := parseDaemonArgs(tc.args)
			if port != tc.wantPort || china != tc.wantChina {
				t.Fatalf(`parseDaemonArgs(%v) = (%d, %v), 期望 (%d, %v)`, tc.args, port, china, tc.wantPort, tc.wantChina)
			}
		})
	}
}
