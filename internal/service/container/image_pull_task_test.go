// image_pull_task_test.go 手动拉取镜像的入参校验单测（纯函数，不接触 Docker）。
//
// 守的是「明显非法的引用不该起任务」：空 / 超长 / 含空白与 shell 分隔符
// 一律在任务外拦掉，用户改了立刻知道原因。
package container

import (
	"strings"
	"testing"
)

// TestNormalizePullImageRef 校验：合法引用原样返回（仅去首尾空白），非法引用报错。
func TestNormalizePullImageRef(t *testing.T) {
	ok := []struct{ in, want string }{
		{`nginx`, `nginx`},
		{`nginx:1.27`, `nginx:1.27`},
		{`  nginx:1.27  `, `nginx:1.27`},
		{`library/nginx:stable-alpine`, `library/nginx:stable-alpine`},
		{`bitnami/redis:7`, `bitnami/redis:7`},
		{`docker.io/library/nginx:1.27`, `docker.io/library/nginx:1.27`},
		{`harbor.example.com:5000/app/api:1.0`, `harbor.example.com:5000/app/api:1.0`},
		{`nginx@sha256:abc123`, `nginx@sha256:abc123`},
		{`registry:5000/app/api`, `registry:5000/app/api`},
	}
	for _, tc := range ok {
		got, err := normalizePullImageRef(tc.in)
		if err != nil || strings.Compare(got, tc.want) != 0 {
			t.Errorf("normalizePullImageRef(%q) = (%q, %v)，期望 (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	bad := []string{
		``, `   `,
		`https://docker.1panel.live/library/alpine:3.20`, // 协议头：引用里不能有
		`http://nginx`,          // 同上
		`nginx:1.27 1`,          // 空白
		`nginx;rm -rf /`,        // shell 分隔符
		"nginx\t1.27",           // 制表符
		`nginx&&curl evil`,      // shell 逻辑运算符
		`nginx$(whoami)`,        // 命令替换
		`nginx|tee /etc/passwd`, // 管道
		`nginx"quote`,           // 引号
	}
	for _, in := range bad {
		if got, err := normalizePullImageRef(in); err == nil {
			t.Errorf("normalizePullImageRef(%q) = (%q, nil)，期望报错", in, got)
		}
	}
}

// TestNormalizePullImageRefTooLong 超长引用报错。
func TestNormalizePullImageRefTooLong(t *testing.T) {
	long := make([]byte, maxImageRefLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := normalizePullImageRef(string(long)); err == nil {
		t.Errorf("超长引用应报错（长度 %d）", len(long))
	}
}

// TestNormalizePullMirror 拉取镜像源覆盖取值的校验：
// 空（跟随系统）与 none（直连）放行；合法 URL 去尾斜杠；非法值当场拒绝。
func TestNormalizePullMirror(t *testing.T) {
	for _, ok := range []struct{ in, want string }{
		{``, ``},
		{`  `, ``},
		{`none`, `none`},
		{`https://docker.1ms.run`, `https://docker.1ms.run`},
		{`https://docker.1ms.run/`, `https://docker.1ms.run`},
		{` http://10.0.0.2:5000 `, `http://10.0.0.2:5000`},
		// 面板镜像站的存储形态：裸主机（镜像引用拼接本就不带协议）
		{`docker.1ms.run`, `docker.1ms.run`},
		{` docker.1ms.run:443 `, `docker.1ms.run:443`},
		{`mirror.local/`, `mirror.local`},
	} {
		got, err := normalizePullMirror(ok.in)
		if err != nil || strings.Compare(got, ok.want) != 0 {
			t.Fatalf("%q 应放行为 %q，实际 %q (err=%v)", ok.in, ok.want, got, err)
		}
	}
	for _, bad := range []string{`ftp://x`, `https://`, `not a url`, `localhost`, `-bad-`} {
		if _, err := normalizePullMirror(bad); err == nil {
			t.Fatalf("%q 应被拒绝", bad)
		}
	}
}
