package app

import (
	"testing"
)

// ---------- 启动参数解析 ----------

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"空参数", nil, cliOptions{}},
		{"-c 短参数", []string{"-c=config/config.toml"}, cliOptions{config: "config/config.toml"}},
		{"-config 长参数", []string{"-config=config/config.yaml"}, cliOptions{config: "config/config.yaml"}},
		{"--config 双横线", []string{"--config=/etc/gopanel.toml"}, cliOptions{config: "/etc/gopanel.toml"}},
		{"-conf 兼容名", []string{"-conf=a.toml"}, cliOptions{config: "a.toml"}},
		{"值两侧空白剔除", []string{"-c=  /tmp/a.toml  "}, cliOptions{config: "/tmp/a.toml"}},
		{"-version", []string{"-version"}, cliOptions{version: true}},
		{"--version", []string{"--version"}, cliOptions{version: true}},
		{"-v", []string{"-v"}, cliOptions{version: true}},
		{"-v=1", []string{"-v=1"}, cliOptions{version: true}},
		{"-v=true", []string{"-v=true"}, cliOptions{version: true}},
		{"-v=on", []string{"-v=on"}, cliOptions{version: true}},
		{"-v=0 视为版本号而非开关", []string{"-v=0"}, cliOptions{}},
		{"-v=v5.4.0 视为版本号", []string{"-v=v5.4.0"}, cliOptions{}},
		{"-help", []string{"-help"}, cliOptions{help: true}},
		{"--help", []string{"--help"}, cliOptions{help: true}},
		{"-h", []string{"-h"}, cliOptions{help: true}},
		{"help 子命令", []string{"help"}, cliOptions{help: true}},
		{"空格分隔写法被忽略", []string{"-c", "config/config.toml"}, cliOptions{}},
		{"遗留裸参数被忽略", []string{"-p", "12395", "-host", "0.0.0.0"}, cliOptions{}},
		{"空字符串参数跳过", []string{"", "   "}, cliOptions{}},
		{"混合参数", []string{"-p", "12395", "-c=/tmp/x.toml", "-version"}, cliOptions{config: "/tmp/x.toml", version: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}
