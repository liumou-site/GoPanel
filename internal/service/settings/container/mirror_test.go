// mirror_test.go 镜像站地址归一化与校验的单测（纯函数，不依赖数据库）。
package container

import "testing"

// TestNormalizeImageMirror 归一化只做减法：协议 / 路径 / 结尾斜杠都去掉，
// 留下能直接拼进镜像引用的「主机[:端口]」。
func TestNormalizeImageMirror(t *testing.T) {
	cases := map[string]string{
		``:                             ``,
		`docker.1ms.run`:               `docker.1ms.run`,
		`https://docker.1ms.run/`:      `docker.1ms.run`,
		`http://docker.1ms.run/v1/`:    `docker.1ms.run`,
		`//docker.1ms.run`:             `docker.1ms.run`,
		`HTTPS://Docker.1MS.Run/`:      `docker.1ms.run`,
		`docker.1ms.run:5000/`:         `docker.1ms.run:5000`,
		`https://docker.1ms.run:5000/`: `docker.1ms.run:5000`,
	}
	for in, want := range cases {
		if got := NormalizeImageMirror(in); got != want {
			t.Errorf("NormalizeImageMirror(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestValidateImageMirror 留空表示不启用；带协议 / 路径 / 斜杠的写法被接受
// 并归一化；纯路径等无法解析成主机的写法被拒。
func TestValidateImageMirror(t *testing.T) {
	valid := map[string]string{
		``:                             ``,
		`   `:                          ``,
		`docker.1ms.run`:               `docker.1ms.run`,
		`https://docker.1ms.run/`:      `docker.1ms.run`,
		`docker.1ms.run:5000`:          `docker.1ms.run:5000`,
		`http://docker.1ms.run/v1`:     `docker.1ms.run`,
		`docker.1ms.run/library/nginx`: `docker.1ms.run`, // 带路径只取主机
	}
	for in, want := range valid {
		got, err := ValidateImageMirror(in)
		if err != nil {
			t.Errorf("ValidateImageMirror(%q) 不应报错: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ValidateImageMirror(%q) = %q，期望 %q", in, got, want)
		}
	}

	invalid := []string{
		`/`,
		`///`,
		`http://`,
		`docker 1ms.run`,          // 含空格（不是合法主机）
		string(make([]byte, 300)), // 超长
	}
	for _, in := range invalid {
		if _, err := ValidateImageMirror(in); err == nil {
			t.Errorf("ValidateImageMirror(%q) 应被拒绝", in)
		}
	}
}
