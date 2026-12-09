// user_engine_init_test.go 用户级引擎自动初始化：单元落盘、命令编排与参数校验。
package container

import (
	"net"
	"os"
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
