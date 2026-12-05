// store_spec_export_test.go 应用描述反向序列化（MarshalTOML）的往返单测：
// 全部声明段经回写后必须能被 ParseStoreApp 原样解析回来。
package service

import (
	"strings"
	"testing"
)

func TestStoreSpecMarshalTOMLRoundTrip(t *testing.T) {
	source := `
schema = "gopanel.store/v1"
ident = "demo-app"
name = "演示应用"
version = "2.1.0"
category = "database"
type = ["docker", "binary"]
open_source = true
website = "https://demo.example.com"
homepage = "https://github.com/example/demo"
repository = "https://github.com/example/demo"
author = "Example"
summary = "一句话简介"
description = "详细描述"
tags = ["db", "demo"]
updated = "2026-11-01"
arch = ["amd64", "arm64"]
compose = """
services:
  demo:
    image: demo:${TAG}
    ports:
      - "${PORT}:80"
"""

[[options]]
name = "TAG"
key = "TAG"
label = "版本标签"
type = "string"
default = "1.0"

[[options]]
name = "PORT"
key = "PORT"
label = "端口"
type = "port"
default = 8080

[[volumes]]
host = "./data"
container = "/var/lib/demo"
read_only = false
uid = 10001

[[ports]]
host = "${PORT}"
container = "80"
type = "http"
description = "Web 管理界面"

[[healthchecks]]
service = "demo"
type = "http"
port = "80"
path = "/health"
interval = 30

[[networks]]
name = "demo-net"
subnet = "172.20.0.0/16"
gateway = "172.20.0.1"
service = "demo"
static_ip = "172.20.0.10"

[[channels]]
name = "stable"
label = "稳定版"
image = "registry.example.com/demo:${TAG}"
default = true

[[databases]]
types = ["mysql"]
required = false

[permissions]
host_network = false
cap_add = ["NET_RAW"]
description = "扫描需要原始套接字"

[binary]
url = "https://example.com/demo-${ARCH}.tar.gz"
binary_path = "demo-${ARCH}/demo"
symlink = true
version_arg = "-v"
unit = """
[Unit]
Description=demo
[Service]
ExecStart=/usr/local/bin/demo
"""
`
	spec, err := ParseStoreApp([]byte(source))
	if err != nil {
		t.Fatalf(`解析源描述失败: %v`, err)
	}
	out, err := spec.MarshalTOML()
	if err != nil {
		t.Fatalf(`回写失败: %v`, err)
	}
	again, err := ParseStoreApp(out)
	if err != nil {
		t.Fatalf(`回写结果无法解析（%v）\n%s`, err, string(out))
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{`ident`, again.Ident, `demo-app`},
		{`website`, again.Website, `https://demo.example.com`},
		{`homepage`, again.Homepage, `https://github.com/example/demo`},
		{`icon 按官网推导`, again.Icon, `https://demo.example.com/favicon.ico`},
		{`version`, again.Version, `2.1.0`},
		{`type`, again.Type, `docker`},
		{`author`, again.Author, `Example`},
		{`compose`, again.Compose, spec.Compose},
		{`options`, len(again.Options), 2},
		{`option default`, again.Options[1].Default, `8080`},
		{`option min` /* 数字默认值以字符串承载 */, again.Options[0].Default, `1.0`},
		{`volumes`, len(again.Volumes), 1},
		{`volume uid`, again.Volumes[0].UID, `10001`},
		{`ports`, len(again.Ports), 1},
		{`port description`, again.Ports[0].Description, `Web 管理界面`},
		{`healthchecks`, len(again.HealthChecks), 1},
		{`networks`, len(again.Networks), 1},
		{`channels`, len(again.Channels), 1},
		{`channel image`, again.Channels[0].Image, `registry.example.com/demo:${TAG}`},
		{`arch`, strings.Join(again.Arch, `,`), `amd64,arm64`},
		{`databases`, len(again.Databases), 1},
		{`permissions cap`, strings.Join(again.Permissions.CapAdd, `,`), `NET_RAW`},
		{`binary url`, again.Binary.URL, `https://example.com/demo-${ARCH}.tar.gz`},
		{`binary path`, again.Binary.BinaryPath, `demo-${ARCH}/demo`},
		{`binary symlink`, again.Binary.Symlink, true},
		{`binary version_arg`, again.Binary.VersionArg, `-v`},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf(`%s 往返不一致：got %v want %v`, c.name, c.got, c.want)
		}
	}
}

// TestStoreExportSpecPinning 导出描述的改写口径：架构仅本机 / 类型单一化 /
// 渠道镜像与镜像参数固化为 .env 实际值 / 非镜像参数保持默认值
