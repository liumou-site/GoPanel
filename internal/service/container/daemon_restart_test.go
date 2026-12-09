package container

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// daemon_restart_test.go 安全重启的确认校验、配置预检与备份/还原能力。
// 真实重启（会重启本机 Docker）需显式开启，CI 默认跳过。

func TestRestartDaemonConfirmRejected(t *testing.T) {
	s := &Service{}
	for _, confirm := range []string{``, `确认`, `确认重启Docker`, ` restart `, `重启确认`} {
		if _, err := s.RestartDaemon(confirm); !errors.Is(err, ErrRestartConfirm) {
			t.Errorf("confirm=%q 应拒绝执行并返回 ErrRestartConfirm，实际 %v", confirm, err)
		}
	}
}

// TestVerifyDaemonRestartSyntax 预检语法关：非法 JSON 必须被拦下（这是
// 「改配置导致 Docker 起不来」的最常见原因）。
func TestVerifyDaemonRestartSyntax(t *testing.T) {
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{`空对象`, `{}`, true},
		{`正常配置`, `{"live-restore": true, "log-opts": {"max-size": "10m"}}`, true},
		{`缺右括号`, `{"iptables": true`, false},
		{`尾随逗号`, `{"iptables": true,}`, false},
		{`非对象`, `["not", "an", "object"]`, false},
		{`空文本`, ``, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + `/daemon.json`
			if err := os.WriteFile(path, []byte(tc.in), 0o600); err != nil {
				t.Fatal(err)
			}
			// 版本未知：只验证语法关，版本关不参与（拿不到版本就不下结论）
			got := verifyDaemonRestartAt(path, DockerVersion{}, false)
			if tc.ok && got.Blocked {
				t.Errorf("应通过预检，实际被拦: %s", got.Reason)
			}
			if !tc.ok && !got.Blocked {
				t.Errorf("应被预检拦下，实际放行")
			}
		})
	}
}

// TestVerifyDaemonRestartFileMissing 文件不存在视为通过（默认配置）。
func TestVerifyDaemonRestartFileMissing(t *testing.T) {
	got := verifyDaemonRestartAt(t.TempDir()+`/absent.json`, DockerVersion{}, false)
	if got.Blocked {
		t.Fatalf("文件不存在应通过预检: %s", got.Reason)
	}
}

// TestVerifyDaemonRestartCombination 语法合法但组合致命的配置也要在重启前拦下。
//
// 场景是「旧版面板写下的文件」或「手工改过的文件」：语法没问题，重启却必挂。
// 组合关与引擎版本无关，版本未知时同样要生效。
func TestVerifyDaemonRestartCombination(t *testing.T) {
	cases := []struct {
		name string
		body string
		ok   bool
	}{
		{name: `开 IPv6 没填地址池`, body: `{"ipv6": true}`, ok: false},
		{name: `开 ip6tables 没开试验特性`, body: `{"ipv6": true, "ip6tables": true, "fixed-cidr-v6": "fd00:abcd::/64"}`, ok: false},
		{name: `完整合法组合`, body: `{"ipv6": true, "ip6tables": true, "experimental": true, "fixed-cidr-v6": "fd00:abcd::/64"}`, ok: true},
		{name: `没开 IPv6（残留字段无所谓）`, body: `{"ip6tables": true}`, ok: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + `/daemon.json`
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			got := verifyDaemonRestartAt(path, DockerVersion{}, false)
			if tc.ok && got.Blocked {
				t.Fatalf("合法配置被误拦: %s", got.Reason)
			}
			if !tc.ok && !got.Blocked {
				t.Fatal("会写死 dockerd 的组合未被拦下")
			}
		})
	}
}

// TestBackupAndRestoreDaemonJSON 备份 → 改写 → 还原，文件内容应逐字节回到原样。
func TestBackupAndRestoreDaemonJSON(t *testing.T) {
	dir := t.TempDir()
	path := dir + `/daemon.json`
	original := []byte("{\n  \"iptables\": true\n}\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := backupDaemonJSONAt(path)
	if err != nil {
		t.Fatalf("备份应成功: %v", err)
	}
	if !b.Existed || strings.Compare(b.Path, ``) == 0 {
		t.Fatalf("应生成备份文件: %+v", b)
	}
	// 模拟重启期间配置被改写（甚至写坏）
	if err := os.WriteFile(path, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := restoreDaemonJSONTo(b, path); err != nil {
		t.Fatalf("还原应成功: %v", err)
	}
	// #nosec G304 -- 路径来自 t.TempDir()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("还原后应存在 daemon.json: %v", err)
	}
	if strings.Compare(string(got), string(original)) != 0 {
		t.Fatalf("还原内容不符: %q", got)
	}
}

// TestRestoreDaemonJSONWhenOriginallyAbsent 重启前没有 daemon.json 时，
// 还原应把文件删掉（回到「什么都没有」的现场），而不是留一个空 JSON。
func TestRestoreDaemonJSONWhenOriginallyAbsent(t *testing.T) {
	path := t.TempDir() + `/daemon.json`
	b, err := backupDaemonJSONAt(path)
	if err != nil {
		t.Fatalf("备份应成功: %v", err)
	}
	if b.Existed {
		t.Fatal("文件不存在时不应标记为已备份")
	}
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := restoreDaemonJSONTo(b, path); err != nil {
		t.Fatalf("还原应成功: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("还原后文件应被移除，实际 err=%v", err)
	}
}

// TestPruneDaemonBackups 备份份数超限时删最旧（保留最近 N 份）。
func TestPruneDaemonBackups(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < daemonBackupKeep+5; i++ {
		name := fmt.Sprintf(`20260101-%06d.000.json`, i)
		if err := os.WriteFile(dir+`/`+name, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pruneDaemonBackups(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != daemonBackupKeep {
		t.Fatalf("应保留 %d 份，实际 %d", daemonBackupKeep, len(entries))
	}
}

// TestRestoreDaemonJSONWithoutBackup 无备份时还原必须报错（不能假装成功）。
func TestRestoreDaemonJSONWithoutBackup(t *testing.T) {
	if err := restoreDaemonJSON(nil); err == nil {
		t.Fatal("无备份时还原应返回错误")
	}
}

// TestDescribeDaemonBackup 备份描述文案（写进结果详情）。
func TestDescribeDaemonBackup(t *testing.T) {
	if got := describeDaemonBackup(nil); strings.Compare(got, `未备份（备份失败或未执行）`) != 0 {
		t.Fatalf("nil 备份描述不符: %s", got)
	}
	if got := describeDaemonBackup(&daemonBackup{Existed: false}); strings.Compare(got, ``) == 0 {
		t.Fatal("「重启前无配置」应有说明")
	}
	if got := describeDaemonBackup(&daemonBackup{Path: `/x/y.json`, Existed: true}); strings.Compare(got, `/x/y.json`) != 0 {
		t.Fatalf("有备份时应给出路径: %s", got)
	}
}

// TestBuildRestartReportEmptyLogs 日志取不到时报告仍要完整（报告不该因日志缺
// 失而变空号）。
func TestBuildRestartReportEmptyLogs(t *testing.T) {
	rc := &restartContext{}
	rc.step(`备份旧配置`, true, `/etc/docker/daemon.json.d/x.json`, 0)
	rc.step(`重启 Docker 服务`, false, `systemctl restart docker 失败: exit 1`, 1)
	report := buildRestartReport(`重启失败`, rc, &DaemonLogs{Note: `未读取到日志`}, false)
	for _, want := range []string{`【Docker 重启报告】`, `结论：重启失败`, `【执行步骤】`, `✘ 重启 Docker 服务`, `未读取到日志`} {
		if !strings.Contains(report, want) {
			t.Errorf("报告应包含 %q，实际：\n%s", want, report)
		}
	}
}

// TestRestartDaemonReal 真实重启验证（高危：会重启本机 Docker）。
// 设置环境变量 GOPANEL_TEST_RESTART_DOCKER=1 显式开启，CI 默认跳过。
func TestRestartDaemonReal(t *testing.T) {
	if strings.Compare(os.Getenv("GOPANEL_TEST_RESTART_DOCKER"), "1") != 0 {
		t.Skip("需要 GOPANEL_TEST_RESTART_DOCKER=1 显式开启（会真实重启本机 Docker）")
	}
	s := &Service{}
	res, err := s.RestartDaemon(RestartConfirmText)
	if err != nil {
		t.Fatalf("重启失败: %v", err)
	}
	if !res.Restarted {
		t.Fatalf("重启未成功: %s", res.Summary)
	}
	t.Logf("Docker 已重启并恢复就绪，耗时 %d 秒", res.ElapsedSeconds)
}
