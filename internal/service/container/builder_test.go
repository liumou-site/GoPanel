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

func TestListBuildersCacheSize(t *testing.T) {
	writeFakeBuilderDocker(t, `
if [ "$1" = "buildx" ] && [ "$2" = "ls" ] && [ "$3" = "--format" ]; then
  printf '%s\n' '{"Name":"ci","Driver":"docker-container","Nodes":[{"Name":"ci0","Endpoint":"unix:///var/run/docker.sock","Status":"running"}]}'
  exit 0
fi
if [ "$1" = "buildx" ] && [ "$2" = "ls" ]; then
  printf '%s\n' 'ci* docker-container'
  exit 0
fi
if [ "$1" = "buildx" ] && [ "$2" = "du" ]; then
  printf 'Reclaimable:\t1.5GB\nTotal:\t16.85GB\n'
  exit 0
fi
exit 7
`)
	rows, err := Svc.ListBuilders()
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListBuilders 失败: rows=%+v err=%v", rows, err)
	}
	if rows[0].CacheBytes == nil || *rows[0].CacheBytes != 16850000000 {
		t.Fatalf("缓存大小解析错误: %v", rows[0].CacheBytes)
	}
}

func TestRemoveContextBuilderFallsBackToContextRemove(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"
if [ "$1" = "buildx" ] && [ "$2" = "rm" ]; then
  echo "failed to remove arm64: context builder cannot be removed, run docker context rm arm64 to remove this context" >&2
  exit 1
fi
exit 0
`)
	t.Setenv(`FAKE_DOCKER_LOG`, filepath.Join(dir, `rm.log`))
	if err := Svc.RemoveBuilder(`arm64`); err != nil {
		t.Fatalf("context 构建器删除失败: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, `rm.log`))
	if !strings.Contains(string(data), "context rm arm64") {
		t.Fatalf("应回退执行 docker context rm: %s", data)
	}
}

func TestParseBuilderHumanBytes(t *testing.T) {
	cases := map[string]int64{
		"0B": 0, "4.128kB": 4128, "933MB": 933000000, "16.85GB": 16850000000,
	}
	for in, want := range cases {
		got, err := parseBuilderHumanBytes(in)
		if err != nil || got != want {
			t.Fatalf("parse %s = %d, err=%v, want %d", in, got, err, want)
		}
	}
}

func TestUseContextBuilderRejectsClearError(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"
if [ "$1" = "buildx" ] && [ "$2" = "use" ] && [ "$3" = "edge-ctx" ]; then
  echo "ERROR: docker context use edge-ctx to switch to context edge-ctx" >&2
  exit 1
fi
exit 0
`)
	t.Setenv(`FAKE_DOCKER_LOG`, filepath.Join(dir, `use.log`))
	err := Svc.UseBuilder(`edge-ctx`)
	if err == nil || !strings.Contains(err.Error(), `不支持设为当前`) {
		t.Fatalf("应明确拒绝 Docker context 构建器设为当前: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, `use.log`))
	if strings.Contains(string(data), "context use edge-ctx") {
		t.Fatalf("不应改动全局 Docker context: %s", data)
	}
}

func TestPruneContextBuilderFallsBackToContextPrune(t *testing.T) {
	dir := writeFakeBuilderDocker(t, `
printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"
if [ "$1" = "buildx" ] && [ "$2" = "prune" ] && [ "$4" = "edge-ctx" ]; then
  echo "ERROR: use docker --context=edge-ctx buildx to switch" >&2
  exit 1
fi
if [ "$1" = "--context=edge-ctx" ] && [ "$2" = "buildx" ] && [ "$3" = "prune" ]; then
  echo "Total: 0B"
  exit 0
fi
exit 7
`)
	t.Setenv(`FAKE_DOCKER_LOG`, filepath.Join(dir, `prune.log`))
	out, err := Svc.PruneBuilder(`edge-ctx`)
	if err != nil || !strings.Contains(out, `Total: 0B`) {
		t.Fatalf("context 构建器清理失败: out=%q err=%v", out, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, `prune.log`))
	if !strings.Contains(string(data), "--context=edge-ctx buildx prune --force") {
		t.Fatalf("应回退执行 --context 清理: %s", data)
	}
}

func TestIsolatedDockerConfigDirSeparatesBuildxState(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, `contexts`), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, `config.json`), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(`DOCKER_CONFIG`, base)
	dir, err := isolatedDockerConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if info, err := os.Lstat(filepath.Join(dir, `buildx`)); err != nil || !info.IsDir() {
		t.Fatalf("应创建独立 buildx 目录: %v", err)
	}
	if target, err := os.Readlink(filepath.Join(dir, `contexts`)); err != nil || target != filepath.Join(base, `contexts`) {
		t.Fatalf("应共享 contexts 目录: target=%q err=%v", target, err)
	}
	if target, err := os.Readlink(filepath.Join(dir, `config.json`)); err != nil || target != filepath.Join(base, `config.json`) {
		t.Fatalf("应共享 config.json: target=%q err=%v", target, err)
	}
}

func TestMergeEnvOverrides(t *testing.T) {
	got := mergeEnvOverrides([]string{`A=1`, `DOCKER_CONFIG=/old`}, []string{`DOCKER_CONFIG=/new`})
	joined := strings.Join(got, `;`)
	if strings.Contains(joined, `DOCKER_CONFIG=/old`) || !strings.Contains(joined, `DOCKER_CONFIG=/new`) || !strings.Contains(joined, `A=1`) {
		t.Fatalf("环境变量覆盖结果异常: %v", got)
	}
}
