package container

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderBuilderBuildkitConfig(t *testing.T) {
	got := renderBuilderBuildkitConfig([]string{`https://docker.1ms.run`, `https://mirror.example.com`})
	want := "[registry.\"docker.io\"]\n  mirrors = [\"https://docker.1ms.run\", \"https://mirror.example.com\"]\n"
	if got != want {
		t.Fatalf("BuildKit 配置不符\n实际:\n%s\n期望:\n%s", got, want)
	}
}

func TestCreateBuilderWithRegistryMirrors(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
{
  printf '%s\n' "$@"
  prev=""
  for a in "$@"; do
    if [ "$prev" = "--buildkitd-config" ]; then
      printf '%s\n' '---CONFIG---'
      cat "$a"
    fi
    prev="$a"
  done
} > "$FAKE_DOCKER_LOG"
exit 0
`)
	logPath := filepath.Join(dir, `mirror-args.log`)
	t.Setenv(`FAKE_DOCKER_LOG`, logPath)
	_, err := Svc.CreateBuilder(&BuilderCreateInput{
		Name:            `ci-mirror`,
		Driver:          `docker-container`,
		RegistryMirrors: []string{` https://docker.1ms.run/ `, `https://mirror.example.com`, ``, `https://docker.1ms.run`},
	})
	if err == nil || !strings.Contains(err.Error(), `镜像加速地址重复`) {
		t.Fatalf("重复镜像加速地址应报错，实际 %v", err)
	}

	_, err = Svc.CreateBuilder(&BuilderCreateInput{
		Name:            `ci-mirror`,
		Driver:          `docker-container`,
		RegistryMirrors: []string{` https://docker.1ms.run/ `, ``, `https://mirror.example.com`},
	})
	if err != nil {
		t.Fatalf("CreateBuilder 不应报错: %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取调用日志失败: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "--buildkitd-config\n") {
		t.Fatalf("应传入 --buildkitd-config 参数，实际:\n%s", text)
	}
	if !strings.Contains(text, `mirrors = ["https://docker.1ms.run", "https://mirror.example.com"]`) {
		t.Fatalf("BuildKit 配置应包含归一化后的镜像加速地址，实际:\n%s", text)
	}
	lines := strings.Split(text, "\n")
	configPath := ``
	for i := 0; i < len(lines)-1; i++ {
		if lines[i] == `--buildkitd-config` {
			configPath = lines[i+1]
			break
		}
	}
	if configPath == `` {
		t.Fatalf("未找到临时配置路径:\n%s", text)
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("临时配置应在创建完成后清理: %s", configPath)
	}
}

func TestCreateBuilderRegistryMirrorValidation(t *testing.T) {
	t.Setenv(`PATH`, t.TempDir())
	tooMany := make([]string, 0, builderMaxRegistryMirrors+1)
	for i := 0; i <= builderMaxRegistryMirrors; i++ {
		tooMany = append(tooMany, fmt.Sprintf(`https://mirror-%d.example.com`, i))
	}
	cases := []struct {
		name string
		in   BuilderCreateInput
		want string
	}{
		{name: "缺少协议", in: BuilderCreateInput{Name: `ok`, RegistryMirrors: []string{`docker.1ms.run`}}, want: `镜像加速地址不合法`},
		{name: "非法地址", in: BuilderCreateInput{Name: `ok`, RegistryMirrors: []string{`not a url`}}, want: `镜像加速地址不合法`},
		{name: "换行注入", in: BuilderCreateInput{Name: `ok`, RegistryMirrors: []string{"https://mirror.example.com\nbad"}}, want: `不能包含换行`},
		{name: "数量超限", in: BuilderCreateInput{Name: `ok`, RegistryMirrors: tooMany}, want: `镜像加速地址最多支持 8 个`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Svc.CreateBuilder(&tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望错误包含 %q，实际 %v", tc.want, err)
			}
		})
	}
}
