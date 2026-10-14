// image_pull_task_test.go 手动拉取镜像的入参校验单测（纯函数，不接触 Docker）。
//
// 守的是「明显非法的引用不该起任务」：空 / 超长 / 含空白与 shell 分隔符
// 一律在任务外拦掉，用户改了立刻知道原因。
package docker

import "testing"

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
		if err != nil || got != tc.want {
			t.Errorf("normalizePullImageRef(%q) = (%q, %v)，期望 (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	bad := []string{
		``, `   `,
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
