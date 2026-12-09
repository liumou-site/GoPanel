// mirror_test.go 镜像站地址归一化与校验的单测（纯函数，不依赖数据库）。
package container

import (
	"strings"
	"testing"
)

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
		if got := NormalizeImageMirror(in); strings.Compare(got, want) != 0 {
			t.Errorf("NormalizeImageMirror(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestNormalizeImageMirrorPool 镜像池：归一化、忽略空行；重复 / 超限 / 非法地址报错。
func TestNormalizeImageMirrorPool(t *testing.T) {
	got, err := NormalizeImageMirrorPool([]string{
		`https://Docker.1MS.Run/`,
		`  `,
		`docker.1panel.live:5000`,
	})
	if err != nil {
		t.Fatalf("合法镜像池不应报错: %v", err)
	}
	want := []string{`docker.1ms.run`, `docker.1panel.live:5000`}
	if len(got) != len(want) {
		t.Fatalf("镜像池 = %v，期望 %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf("镜像池 = %v，期望 %v", got, want)
		}
	}

	if _, err := NormalizeImageMirrorPool([]string{`a.example`, `b.example`, `c.example`, `d.example`}); err == nil {
		t.Fatal("超过上限应报错")
	}
	if _, err := NormalizeImageMirrorPool([]string{`///`}); err == nil {
		t.Fatal("非法地址应报错")
	}
	if _, err := NormalizeImageMirrorPool([]string{`docker.1ms.run`, `https://DOCKER.1ms.run/`}); err == nil {
		t.Fatal("归一化后重复的站点应报错")
	}
	if _, err := NormalizeImageMirrorPool([]string{`none`}); err == nil {
		t.Fatal("直连保留值不应作为镜像站保存")
	}
}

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
		if strings.Compare(got, want) != 0 {
			t.Errorf("ValidateImageMirror(%q) = %q，期望 %q", in, got, want)
		}
	}

	invalid := []string{
		`/`,
		`///`,
		`http://`,
		`docker 1ms.run`,          // 含空格（不是合法主机）
		`bad_host.example`,        // 下划线不是合法主机名
		`-bad.example`,            // 段首不能是连字符
		`docker.1ms.run:70000`,    // 端口越界
		`none`,                    // 拉取直连保留值
		string(make([]byte, 300)), // 超长
	}
	for _, in := range invalid {
		if _, err := ValidateImageMirror(in); err == nil {
			t.Errorf("ValidateImageMirror(%q) 应被拒绝", in)
		}
	}
}
