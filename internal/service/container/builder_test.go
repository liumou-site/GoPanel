package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeBuilderDocker(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, `docker`)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("写入伪 docker 失败: %v", err)
	}
	t.Setenv(`PATH`, dir+string(os.PathListSeparator)+os.Getenv(`PATH`))
	t.Setenv(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	return dir
}

func TestListBuildersParsesJSONAndCurrent(t *testing.T) {
	writeFakeBuilderDocker(t, `
if [ "$1" = "buildx" ] && [ "$2" = "ls" ] && [ "$3" = "--format" ] && [ "$4" = "json" ]; then
  printf '%s\n' '{"Name":"default","Driver":"docker","LastActivity":"2026-01-02T03:04:05Z","Dynamic":false,"Nodes":[{"Name":"default","Endpoint":"default","Status":"running","Version":"v0.25.0","Platforms":["linux/amd64"],"Labels":{"worker":"default"}}]}'
  printf '%s\n' '{"Name":"ci","Driver":"docker-container","LastActivity":"2026-02-03T04:05:06Z","Dynamic":false,"Nodes":[{"Name":"ci0","Endpoint":"unix:///var/run/docker.sock","Status":"inactive","Flags":["--debug"],"DriverOpts":{"image":"moby/buildkit:latest"}}]}'
  exit 0
fi
if [ "$1" = "buildx" ] && [ "$2" = "ls" ]; then
  printf '%s\n' 'NAME/NODE     DRIVER/ENDPOINT   STATUS'
  printf '%s\n' 'ci*           docker-container'
  printf '%s\n' ' \_ ci0      \_ unix:///var/run/docker.sock   inactive'
  printf '%s\n' 'default       docker'
  exit 0
fi
echo "unexpected args: $*" >&2
exit 7
`)
	rows, err := Svc.ListBuilders()
	if err != nil {
		t.Fatalf("ListBuilders 不应报错: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应返回 2 个构建器，实际 %d", len(rows))
	}
	def, ci := rows[0], rows[1]
	if def.Name != `default` || def.Status != `running` || def.Current {
		t.Fatalf("default 解析异常: %+v", def)
	}
	if len(def.Nodes) != 1 || def.Nodes[0].BuildkitVersion != `v0.25.0` || def.NodeCount != 1 {
		t.Fatalf("default 节点解析异常: %+v", def.Nodes)
	}
	if def.Nodes[0].Platforms[0] != `linux/amd64` || def.Nodes[0].Labels[`worker`] != `default` {
		t.Fatalf("default 节点平台/标签解析异常: %+v", def.Nodes[0])
	}
	if ci.Name != `ci` || ci.Driver != `docker-container` || ci.Status != `inactive` || !ci.Current {
		t.Fatalf("ci 解析异常（当前标记应为 true）: %+v", ci)
	}
	if len(ci.Nodes) != 1 || ci.Nodes[0].Endpoint != `unix:///var/run/docker.sock` ||
		len(ci.Nodes[0].Flags) != 1 || ci.Nodes[0].DriverOpts[`image`] != `moby/buildkit:latest` {
		t.Fatalf("ci 节点解析异常: %+v", ci.Nodes)
	}
}

func TestCreateBuilderArgsAndEnv(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
{
  printf '%s\n' "$@"
  printf 'DOCKER_HOST=%s\n' "$DOCKER_HOST"
} > "$FAKE_DOCKER_LOG"
exit 0
`)
	logPath := filepath.Join(dir, `args.log`)
	t.Setenv(`FAKE_DOCKER_LOG`, logPath)
	name, err := Svc.CreateBuilder(&BuilderCreateInput{
		Name:           ` ci-builder `,
		Driver:         `docker-container`,
		Endpoint:       `unix:///var/run/docker.sock`,
		Node:           `node-a`,
		Platforms:      []string{`linux/amd64`, `linux/arm64`, `linux/amd64`},
		DriverOpts:     []string{`image=moby/buildkit:latest`, `network=host`},
		BuildkitdFlags: `--debug`,
		Use:            true,
		Bootstrap:      true,
	})
	if err != nil {
		t.Fatalf("CreateBuilder 不应报错: %v", err)
	}
	if name != `ci-builder` {
		t.Fatalf("应返回裁剪后的构建器名 ci-builder，实际 %q", name)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取调用日志失败: %v", err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		`buildx`, `create`, `--name`, `ci-builder`, `--driver`, `docker-container`,
		`--node`, `node-a`, `--platform`, `linux/amd64`, `--platform`, `linux/arm64`,
		`--driver-opt`, `image=moby/buildkit:latest`, `--driver-opt`, `network=host`,
		`--buildkitd-flags`, `--debug`, `--use`, `--bootstrap`,
		`unix:///var/run/docker.sock`, `DOCKER_HOST=unix:///var/run/docker.sock`,
	}
	if strings.Join(got, `|`) != strings.Join(want, `|`) {
		t.Fatalf("buildx 参数不符\n实际: %s\n期望: %s", strings.Join(got, `|`), strings.Join(want, `|`))
	}
}

func TestCreateBuilderValidation(t *testing.T) {
	t.Setenv(`PATH`, t.TempDir())
	cases := []struct {
		name string
		in   BuilderCreateInput
		want string
	}{
		{name: "空名称", in: BuilderCreateInput{Name: ` `}, want: `构建器名称不能为空`},
		{name: "非法名称", in: BuilderCreateInput{Name: `../bad`}, want: `构建器名称不合法`},
		{name: "非法驱动", in: BuilderCreateInput{Name: `ok`, Driver: `docker`}, want: `不支持的构建器驱动`},
		{name: "端点注入", in: BuilderCreateInput{Name: `ok`, Endpoint: `--help`}, want: `构建器端点不能以 - 开头`},
		{name: "节点非法", in: BuilderCreateInput{Name: `ok`, Node: `-node`}, want: `节点构建器名称不合法`},
		{name: "平台非法", in: BuilderCreateInput{Name: `ok`, Platforms: []string{`linux`}}, want: `构建平台格式不合法`},
		{name: "驱动选项非法", in: BuilderCreateInput{Name: `ok`, DriverOpts: []string{`broken`}}, want: `驱动选项格式应为 KEY=VALUE`},
		{name: "参数换行", in: BuilderCreateInput{Name: `ok`, BuildkitdFlags: "a\nb"}, want: `BuildKit 启动参数不能包含换行`},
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

func TestBuilderCommandErrorPassthrough(t *testing.T) {
	writeFakeBuilderDocker(t, `echo "ERROR: builder 'ci' already exists" >&2
exit 1`)
	_, err := Svc.CreateBuilder(&BuilderCreateInput{Name: `ci`})
	if err == nil {
		t.Fatal(`构建器创建失败应返回错误`)
	}
	if !strings.Contains(err.Error(), `docker buildx create 失败`) ||
		!strings.Contains(err.Error(), `ERROR: builder 'ci' already exists`) {
		t.Fatalf("错误应透传 buildx 原文，实际: %v", err)
	}
}

func TestBuilderActionCommands(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"
if [ "$1" = "buildx" ] && [ "$2" = "prune" ]; then
  echo "Total: 1.2MB"
fi
exit 0
`)
	logPath := filepath.Join(dir, `actions.log`)
	t.Setenv(`FAKE_DOCKER_LOG`, logPath)
	if err := Svc.UseBuilder(`ci`); err != nil {
		t.Fatalf("UseBuilder 失败: %v", err)
	}
	if err := Svc.BootstrapBuilder(`ci`); err != nil {
		t.Fatalf("BootstrapBuilder 失败: %v", err)
	}
	if err := Svc.StopBuilder(`ci`); err != nil {
		t.Fatalf("StopBuilder 失败: %v", err)
	}
	if err := Svc.RemoveBuilder(`ci`); err != nil {
		t.Fatalf("RemoveBuilder 失败: %v", err)
	}
	out, err := Svc.PruneBuilder(`ci`)
	if err != nil || !strings.Contains(out, `Total: 1.2MB`) {
		t.Fatalf("PruneBuilder 应返回输出，out=%q err=%v", out, err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取调用日志失败: %v", err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		`buildx use ci`,
		`buildx inspect --bootstrap ci`,
		`buildx stop ci`,
		`buildx rm --force ci`,
		`buildx prune --builder ci --force`,
	}
	if strings.Join(got, `|`) != strings.Join(want, `|`) {
		t.Fatalf("操作命令不符\n实际: %s\n期望: %s", strings.Join(got, `|`), strings.Join(want, `|`))
	}
}
