// image_pull_test.go 镜像站引用拼接的单测（纯函数，不接触 Docker）。
//
// 守的是最容易「改一处忘了另一处」的事：拼接规则必须与 `docker pull` 对
// Docker Hub 的省略写法一致 —— library/ 前缀、显式 docker.io 的处理、
// 非 Hub 仓库不拼接。归一化见 settings/docker 的同名单测。
package container

import (
	"strings"
	"testing"
)

// TestMirrorImageRef 拼接：Hub 镜像补 library/，非 Hub 仓库不拼接。
func TestMirrorImageRef(t *testing.T) {
	cases := []struct {
		mirror, image, want string
		ok                  bool
	}{
		// 省略写法 → 补官方命名空间
		{`docker.1ms.run`, `nginx`, `docker.1ms.run/library/nginx`, true},
		{`docker.1ms.run`, `nginx:1.27`, `docker.1ms.run/library/nginx:1.27`, true},
		{`docker.1ms.run`, `library/nginx`, `docker.1ms.run/library/nginx`, true},
		{`docker.1ms.run`, `nginx:stable-alpine`, `docker.1ms.run/library/nginx:stable-alpine`, true},
		// 摘要引用：摘要原样带过去
		{`docker.1ms.run`, `nginx@sha256:abc`, `docker.1ms.run/library/nginx@sha256:abc`, true},
		{`docker.1ms.run`, `library/nginx@sha256:abc`, `docker.1ms.run/library/nginx@sha256:abc`, true},
		// 用户自己带命名空间（组织镜像）
		{`docker.1ms.run`, `bitnami/redis:7`, `docker.1ms.run/bitnami/redis:7`, true},
		// 显式 docker.io：去掉主机换成镜像站
		{`docker.1ms.run`, `docker.io/library/nginx:1.27`, `docker.1ms.run/library/nginx:1.27`, true},
		{`docker.1ms.run`, `index.docker.io/nginx:1.27`, `docker.1ms.run/library/nginx:1.27`, true},
		// 非 Hub 仓库：镜像站不为其代理
		{`docker.1ms.run`, `harbor.example.com/app/api:1.0`, ``, false},
		{`docker.1ms.run`, `registry:5000/app/api`, ``, false},
		{`docker.1ms.run`, `localhost/app:1`, ``, false},
		{`docker.1ms.run`, `ghcr.io/owner/image:1`, ``, false},
		// 镜像站未配 / 镜像为空：不拼接
		{``, `nginx:1.27`, ``, false},
		{`docker.1ms.run`, ``, ``, false},
		// ISSUE #225：镜像站带协议头 / 尾斜杠时不能把协议拼进引用 ——
		// `https://host/library/alpine:3.20` 引擎只回 invalid reference format
		{`https://docker.1panel.live`, `alpine:3.20`, `docker.1panel.live/library/alpine:3.20`, true},
		{`https://docker.1panel.live/`, `alpine:3.20`, `docker.1panel.live/library/alpine:3.20`, true},
		{`http://10.0.0.2:5000`, `nginx`, `10.0.0.2:5000/library/nginx`, true},
		{`https://mirror.local/path/`, `nginx`, `mirror.local/library/nginx`, true},
		// 只剩斜杠的异常形态：宁可直连，也不拼出引擎看不懂的引用
		{`https://`, `nginx`, ``, false},
		{`///`, `nginx`, ``, false},
	}
	for _, tc := range cases {
		got, ok := mirrorImageRef(tc.mirror, tc.image)
		if ok != tc.ok || strings.Compare(got, tc.want) != 0 {
			t.Errorf("mirrorImageRef(%q, %q) = (%q, %v)，期望 (%q, %v)",
				tc.mirror, tc.image, got, ok, tc.want, tc.ok)
		}
	}
}
