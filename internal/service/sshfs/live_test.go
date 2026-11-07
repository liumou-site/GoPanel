// live_test.go SSHFS 挂载服务的真机联调（默认跳过，SSHFS_GO_LIVE=1 开启）：
// 临时 sqlite 库上走 创建配置 → 检查 / 挂载 → 状态落库 → 卸载 → 删除 全链路，
// 以及开机检查的「远程目录不存在 → 不挂载且原因落库」口径。
// 目标主机默认 root@10.1.33.245（已配免密），经 SSHFS_GO_LIVE_HOST 覆盖。
package sshfs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sshfs "cnb.cool/liuyi178/sshfs-go/sdk"

	"cnb.cool/liumou178/GoPanel/internal/config"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/repository/sshfsmount"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newLiveService 临时 sqlite 库 + 测试主密钥的服务
func newLiveService(t *testing.T) *Service {
	t.Helper()
	t.Setenv(secret.EnvKey, `sshfs-live-test-key`)
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), `gopanel.db`))
	db, err := store.Open(config.DB{Type: `sqlite`, Database: dbPath})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
	return New(sshfsmount.New())
}

// liveSession 真机目标（user@host）
func liveSession(t *testing.T) (string, string) {
	t.Helper()
	if os.Getenv(`SSHFS_GO_LIVE`) != `1` {
		t.Skip(`真机联调未开启（设置 SSHFS_GO_LIVE=1 开启）`)
	}
	sess := os.Getenv(`SSHFS_GO_LIVE_HOST`)
	if sess == `` {
		sess = `root@10.1.33.245`
	}
	idx := strings.Index(sess, `@`)
	if idx <= 0 {
		t.Fatalf(`SSHFS_GO_LIVE_HOST 应为 user@host 形式：%s`, sess)
	}
	return sess[:idx], sess[idx+1:]
}

// TestLiveMountLifecycle 真机全链路：创建（密码认证留待手工，免密为主）→
// 检查 → 挂载 → 经挂载点读文件 → 卸载 → 删除。
func TestLiveMountLifecycle(t *testing.T) {
	user, host := liveSession(t)
	svc := newLiveService(t)
	ctx := context.Background()
	remoteDir := `/tmp/gopanel-sshfs-` + time.Now().Format(`150405`)
	mountPoint := `/tmp/gopanel-sshfs-mnt`

	// 远端准备目录与文件
	res := sshfs.RunSSH(ctx, sshfs.Target{Host: host, User: user}, sshfs.Auth{},
		`mkdir -p `+remoteDir+` && echo gopanel-live > `+remoteDir+`/f.txt`)
	if res.Err != nil {
		t.Fatalf(`准备远程目录失败: %s`, res.Output)
	}
	t.Cleanup(func() {
		_ = sshfs.Unmount(mountPoint, false)
		_ = sshfs.RunSSH(context.Background(),
			sshfs.Target{Host: host, User: user}, sshfs.Auth{}, `rm -rf `+remoteDir)
		_ = os.RemoveAll(mountPoint)
	})

	m, err := svc.Create(&sshfsdata.UpsertRequest{
		Name: `live-test`, Host: host, User: user,
		RemoteDir: remoteDir, MountPoint: mountPoint,
		AuthMode: ``, Enabled: true, AutoMount: true,
	})
	if err != nil {
		t.Fatalf(`创建配置失败: %v`, err)
	}
	// 检查通过（分步明细应全部通过）
	m, checkRes, err := svc.Check(ctx, m.Id)
	if err != nil || m.Reason != `检查通过` {
		t.Fatalf(`检查应通过: %v / %s`, err, m.Reason)
	}
	if !checkRes.OK {
		t.Fatalf(`分步检查应全部通过: %+v`, checkRes.Steps)
	}
	// 挂载
	m, err = svc.Mount(ctx, m.Id)
	if err != nil {
		t.Fatalf(`挂载失败: %v（原因：%s）`, err, m.Reason)
	}
	if m.Status != sshfsdata.StatusMounted || m.Reason != `挂载成功` {
		t.Fatalf(`挂载后状态不符: %s / %s`, m.Status, m.Reason)
	}
	data, rerr := os.ReadFile(filepath.Join(mountPoint, `f.txt`))
	if rerr != nil || strings.TrimSpace(string(data)) != `gopanel-live` {
		t.Fatalf(`经挂载点读取失败: %v %q`, rerr, string(data))
	}
	// 列表状态对齐
	list, _ := svc.List()
	if len(list) != 1 || list[0].Status != sshfsdata.StatusMounted {
		t.Fatalf(`列表状态不符: %+v`, list)
	}
	// 卸载
	m, err = svc.Unmount(m.Id)
	if err != nil || m.Status != sshfsdata.StatusUnmounted || m.Reason != `已卸载` {
		t.Fatalf(`卸载应成功: %v / %s / %s`, err, m.Status, m.Reason)
	}
	// 删除
	if err := svc.Delete(m.Id); err != nil {
		t.Fatalf(`删除失败: %v`, err)
	}
}

// TestLiveBootCheckSkipsMissingDir 开机检查：远程目录不存在 → 不挂载、原因落库。
func TestLiveBootCheckSkipsMissingDir(t *testing.T) {
	user, host := liveSession(t)
	svc := newLiveService(t)
	m, err := svc.Create(&sshfsdata.UpsertRequest{
		Host: host, User: user,
		RemoteDir:  `/tmp/gopanel-no-such-` + time.Now().Format(`150405`),
		MountPoint: `/tmp/gopanel-sshfs-boot-mnt`,
		AuthMode:   ``, Enabled: true, AutoMount: true,
	})
	if err != nil {
		t.Fatalf(`创建配置失败: %v`, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(`/tmp/gopanel-sshfs-boot-mnt`) })

	logs := svc.BootCheckAll(context.Background())
	m, _ = svc.repo.Get(m.Id)
	if m.Status != sshfsdata.StatusUnmounted {
		t.Fatalf(`目录不存在时不应挂载：%s / %s（日志：%v）`, m.Status, m.Reason, logs)
	}
	if !strings.Contains(m.Reason, `开机检查未挂载`) || !strings.Contains(m.Reason, `不存在`) {
		t.Fatalf(`原因应指出未挂载与目录不存在：%s`, m.Reason)
	}
	if _, serr := os.Stat(`/tmp/gopanel-sshfs-boot-mnt`); serr == nil {
		t.Fatal(`检查不过时不应创建挂载点目录`)
	}
}
