// user_engine_init_test.go 用户级引擎自动初始化：单元落盘、命令编排与参数校验。
package container

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubUserInit 替换初始化依赖，返回记录的命令调用。
func stubUserInit(t *testing.T) *[]string {
	t.Helper()
	calls := make([]string, 0, 8)
	oldRun, oldAsTarget := userInitRunCommand, userInitRunAsTarget
	oldDir, oldSock, oldLook := userInitWaitForDir, userInitWaitForSock, userInitLookPath
	oldEuid := userInitGeteuid
	oldPodmanPaths := userInitPodmanUnitPaths
	unitDir := t.TempDir()
	userInitPodmanUnitPaths = func(*user.User) (string, string) {
		return filepath.Join(unitDir, `podman.socket`), filepath.Join(unitDir, `podman.service`)
	}
	userInitRunCommand = func(name string, args ...string) (string, error) {
		calls = append(calls, name+` `+strings.Join(args, ` `))
		return ``, nil
	}
	userInitRunAsTarget = func(u *user.User, runtimeDir, name string, args ...string) (string, error) {
		calls = append(calls, u.Username+` `+runtimeDir+` `+name+` `+strings.Join(args, ` `))
		return ``, nil
	}
	userInitWaitForDir = func(string, time.Duration) error { return nil }
	userInitWaitForSock = func(string, time.Duration) error { return nil }
	userInitLookPath = func(name string) (string, error) { return `/usr/bin/` + name, nil }
	userInitGeteuid = func() int { return 0 }
	t.Cleanup(func() {
		userInitRunCommand, userInitRunAsTarget = oldRun, oldAsTarget
		userInitWaitForDir, userInitWaitForSock, userInitLookPath = oldDir, oldSock, oldLook
		userInitGeteuid = oldEuid
		userInitPodmanUnitPaths = oldPodmanPaths
	})
	return &calls
}

// TestInitializeUserEnginePodman rootless Podman：linger + podman.socket。
func TestInitializeUserEnginePodman(t *testing.T) {
	calls := stubUserInit(t)
	if err := InitializeUserEngine(`podman`, `root`); err != nil {
		t.Fatalf("podman 初始化失败: %v", err)
	}
	joined := strings.Join(*calls, "\n")
	for _, want := range []string{`loginctl enable-linger root`, `enable --now podman.socket`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少命令 %q，实际：\n%s", want, joined)
		}
	}
}

// TestInitializeUserEngineKiri 用户态 Kiri：写单元 + daemon-reload + enable。
func TestInitializeUserEngineKiri(t *testing.T) {
	calls := stubUserInit(t)
	// root 的单元路径落在 /root 下，测试里替换 HOME 不可行；这里只校验命令序列，
	// 单元写入由 TestEnsureKiriUserUnit 覆盖。
	oldHome := userInitKiriUnitPath
	userInitKiriUnitPath = func(u *user.User) string { return filepath.Join(t.TempDir(), `kiri.service`) }
	t.Cleanup(func() { userInitKiriUnitPath = oldHome })

	if err := InitializeUserEngine(`kiri`, `root`); err != nil {
		t.Fatalf("kiri 初始化失败: %v", err)
	}
	joined := strings.Join(*calls, "\n")
	for _, want := range []string{`daemon-reload`, `enable --now kiri.service`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少命令 %q，实际：\n%s", want, joined)
		}
	}
}

// TestInitializeUserEngineValidation 参数校验与特权要求。
func TestInitializeUserEngineValidation(t *testing.T) {
	stubUserInit(t)
	for _, tc := range []struct {
		name    string
		kind    string
		user    string
		euid    int
		wantErr string
	}{
		{name: `类型不支持`, kind: `docker`, user: `root`, euid: 0, wantErr: `仅支持 kiri / podman`},
		{name: `用户为空`, kind: `podman`, user: ``, euid: 0, wantErr: `请选择系统用户`},
		{name: `用户不存在`, kind: `podman`, user: `no-such-user-xyz`, euid: 0, wantErr: `不存在`},
		{name: `非 root`, kind: `podman`, user: `root`, euid: 1, wantErr: `需以 root 运行`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			userInitGeteuid = func() int { return tc.euid }
			err := InitializeUserEngine(tc.kind, tc.user)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("应提示 %q，实际 %v", tc.wantErr, err)
			}
		})
	}
}

// TestEnsureKiriUserUnit 单元落盘：内容可执行、已存在不覆盖。
func TestEnsureKiriUserUnit(t *testing.T) {
	home := t.TempDir()
	u := &user.User{Username: `tester`, Uid: `1000`, Gid: `1000`, HomeDir: home}
	path := kiriUserUnitPath(u)

	created, err := ensureKiriUserUnit(u, path, `/usr/bin/kiri`)
	if err != nil || !created {
		t.Fatalf("首次创建应成功: created=%v err=%v", created, err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取单元失败: %v", err)
	}
	if !strings.Contains(string(body), `ExecStart=/usr/bin/kiri daemon`) {
		t.Fatalf("单元内容缺少 ExecStart: %s", body)
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.IsDir() != true {
		t.Fatalf("单元目录未创建: %v", err)
	}

	if err := os.WriteFile(path, []byte("custom\n"), 0o644); err != nil {
		t.Fatalf("覆盖测试文件失败: %v", err)
	}
	created, err = ensureKiriUserUnit(u, path, `/usr/bin/kiri`)
	if err != nil || created {
		t.Fatalf("已存在时不应覆盖: created=%v err=%v", created, err)
	}
	if body, _ := os.ReadFile(path); strings.Compare(string(body), "custom\n") != 0 {
		t.Fatalf("既有单元被改写: %s", body)
	}
}

// TestUserEngineUnitName 单元名映射。
func TestUserEngineUnitName(t *testing.T) {
	if name := UserEngineUnitName(`podman`); strings.Compare(name, `podman.socket`) != 0 {
		t.Fatalf("podman 单元名错误: %s", name)
	}
	if name := UserEngineUnitName(`KIRI`); strings.Compare(name, `kiri.service`) != 0 {
		t.Fatalf("kiri 单元名错误: %s", name)
	}
}

// TestWaitForUnixSocketPath 就绪与超时两条路径。
func TestWaitForUnixSocketPath(t *testing.T) {
	dir := t.TempDir()
	socket := filepath.Join(dir, `test.sock`)
	ln, err := net.Listen(`unix`, socket)
	if err != nil {
		t.Fatalf("创建测试 socket 失败: %v", err)
	}
	defer func() { _ = ln.Close() }()
	if err := waitForUnixSocketPath(socket, time.Second); err != nil {
		t.Fatalf("已就绪的 socket 应通过: %v", err)
	}
	if err := waitForUnixSocketPath(filepath.Join(dir, `missing.sock`), 50*time.Millisecond); err == nil {
		t.Fatal("不存在的 socket 应超时报错")
	}
}

// TestInitUserPodmanMissingUnit 单元不存在时生成用户级 podman 单元并重试 enable。
func TestInitUserPodmanMissingUnit(t *testing.T) {
	calls := stubUserInit(t)
	dir := t.TempDir()
	socketPath := filepath.Join(dir, `podman.socket`)
	servicePath := filepath.Join(dir, `podman.service`)
	userInitPodmanUnitPaths = func(*user.User) (string, string) { return socketPath, servicePath }

	enableAttempts := 0
	userInitRunAsTarget = func(u *user.User, runtimeDir, name string, args ...string) (string, error) {
		*calls = append(*calls, name+` `+strings.Join(args, ` `))
		if strings.Contains(strings.Join(args, ` `), `enable --now podman.socket`) {
			enableAttempts++
			if enableAttempts == 1 {
				return `Failed to enable unit: Unit podman.socket does not exist`, fmt.Errorf(`exit status 1`)
			}
		}
		return ``, nil
	}
	u := &user.User{Username: `tester`, Uid: `1002`, Gid: `1002`, HomeDir: dir}
	if err := initUserPodman(u, `/run/user/1002`); err != nil {
		t.Fatalf("单元缺失时应自动生成: %v", err)
	}
	if enableAttempts != 2 {
		t.Fatalf("enable 应重试一次，实际次数 %d", enableAttempts)
	}
	joined := strings.Join(*calls, "\n")
	if strings.Count(joined, `daemon-reload`) != 1 || strings.Count(joined, `enable --now podman.socket`) != 2 {
		t.Fatalf("命令序列不符：\n%s", joined)
	}
	socketBody, err := os.ReadFile(socketPath)
	if err != nil || !strings.Contains(string(socketBody), `/run/user/1002/podman/podman.sock`) {
		t.Fatalf("socket 单元内容错误: %s err=%v", socketBody, err)
	}
	serviceBody, err := os.ReadFile(servicePath)
	if err != nil || !strings.Contains(string(serviceBody), `/usr/bin/podman system service --time=0`) {
		t.Fatalf("service 单元内容错误: %s err=%v", serviceBody, err)
	}

	// 既有单元不覆盖，也不重复 daemon-reload。
	if err := os.WriteFile(socketPath, []byte("custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := initUserPodman(u, `/run/user/1002`); err != nil {
		t.Fatalf("二次初始化应成功: %v", err)
	}
	if body, _ := os.ReadFile(socketPath); strings.Compare(string(body), "custom\n") != 0 {
		t.Fatalf("既有单元被覆盖: %s", body)
	}
	if strings.Count(strings.Join(*calls, "\n"), `daemon-reload`) != 1 {
		t.Fatal("既有单元不应重复 daemon-reload")
	}
}

// TestInitUserPodmanMissingBinary 没有安装 podman 时给出可操作提示。
func TestInitUserPodmanMissingBinary(t *testing.T) {
	stubUserInit(t)
	userInitRunAsTarget = func(u *user.User, runtimeDir, name string, args ...string) (string, error) {
		return `Failed to enable unit: Unit podman.socket does not exist`, fmt.Errorf(`exit status 1`)
	}
	userInitLookPath = func(string) (string, error) { return ``, exec.ErrNotFound }
	err := initUserPodman(&user.User{Username: `tester`, HomeDir: t.TempDir()}, `/run/user/1002`)
	if err == nil || !strings.Contains(err.Error(), `未安装 podman`) {
		t.Fatalf("应提示未安装 podman，实际 %v", err)
	}
}

// TestUserInitUnitMissing systemd 单元缺失输出的识别。
func TestUserInitUnitMissing(t *testing.T) {
	for _, tc := range []struct {
		out  string
		want bool
	}{
		{out: `Failed to enable unit: Unit podman.socket does not exist`, want: true},
		{out: `Failed to enable unit: File podman.socket: No such file or directory`, want: true},
		{out: `Failed to enable unit: Access denied`, want: false},
	} {
		if got := userInitUnitMissing(tc.out); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.out, got, tc.want)
		}
	}
}
