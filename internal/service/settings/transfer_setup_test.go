// transfer_setup_test.go 配置导入导出的测试夹具：共享库、基线重置、配置包构造。
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

var (
	transferDBOnce sync.Once
	transferDBErr  error
)

// ensureTransferDB 准备进程内共享的临时库。
//
// 共用一份的原因：各设置组都有内存缓存（访问地址 / DNS / 登录背景 / 镜像站），
// 每个用例换一个库就会读到上一轮缓存的残影；共享一份库让缓存与库始终同源。
func ensureTransferDB(t *testing.T) {
	t.Helper()
	transferDBOnce.Do(func() {
		dir, err := os.MkdirTemp(``, `gopanel-transfer-`)
		if err != nil {
			transferDBErr = err
			return
		}
		db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.ToSlash(filepath.Join(dir, `transfer.db`))})
		if err != nil {
			transferDBErr = err
			return
		}
		store.SetDefault(db)
		transferDBErr = store.Migrate(db)
	})
	if transferDBErr != nil {
		t.Fatalf("准备测试库失败: %v", transferDBErr)
	}
}

// pointResolvConfToTemp 把 DNS 落盘路径指到临时文件，避免测试改动宿主机 resolv.conf。
func pointResolvConfToTemp(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), `resolv.conf`)
	if err := os.WriteFile(path, []byte("nameserver 127.0.0.53\n"), 0o600); err != nil {
		t.Fatalf("准备临时 resolv.conf 失败: %v", err)
	}
	resolvConfPathFn = func() string { return path }
	t.Cleanup(func() { resolvConfPathFn = func() string { return `/etc/resolv.conf` } })
	return path
}

// transferDoc 构造一份「另一台机器」的配置包。
func transferDoc() *settingsdata.TransferDoc {
	return &settingsdata.TransferDoc{
		Kind:         settingsdata.TransferKind,
		Version:      settingsdata.TransferVersion,
		ExportedAt:   1_700_000_000,
		PanelVersion: `v1.2.3`,
		Source:       settingsdata.TransferSource{DBType: `sqlite`, OS: `linux`, Arch: `amd64`},
		Settings: settingsdata.TransferSettings{
			Access:   &settingsdata.TransferAccess{Address: `https://panel.example.com`},
			DNS:      &settingsdata.TransferDNS{Enabled: true, Servers: []string{`1.1.1.1`, `8.8.8.8`}},
			LoginBg:  &settingsdata.TransferLoginBg{Enabled: true, Source: `url`, URL: `https://cdn.example.com/bg.png`, Mask: 40},
			TimeSync: &settingsdata.TransferTimeSync{Servers: []string{`ntp.tencent.com`}},
			ImageMirror: &settingsdata.TransferImageMirror{
				Mirrors: []string{`https://docker.1ms.run/`}, Custom: true,
			},
		},
	}
}

// resetTransferBaseline 把五项设置重置为固定基线，让用例不依赖执行顺序。
func resetTransferBaseline(t *testing.T) {
	t.Helper()
	pointResolvConfToTemp(t)
	if err := AccessSave(``); err != nil {
		t.Fatalf("重置访问地址失败: %v", err)
	}
	if _, err := DnsSaveAndApply(&settingsdata.SaveRequest{Enabled: false}); err != nil {
		t.Fatalf("重置 DNS 失败: %v", err)
	}
	if _, err := LoginBgSave(&settingsdata.LoginBgSaveRequest{
		Enabled: false, Source: `url`, URL: `https://example.com/old.png`,
	}, true); err != nil {
		t.Fatalf("重置登录背景失败: %v", err)
	}
	if _, err := TimeSyncSaveServers([]string{`ntp.aliyun.com`}); err != nil {
		t.Fatalf("重置 NTP 失败: %v", err)
	}
	if _, err := containersvc.ImageMirrorResetPool(); err != nil {
		t.Fatalf("重置镜像池失败: %v", err)
	}
}

// transferRaw 序列化配置包。
func transferRaw(t *testing.T, doc *settingsdata.TransferDoc) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化配置包失败: %v", err)
	}
	return raw
}

// TestTransferExportShape 导出包结构：标识 / 版本 / 五项设置 / 不导出项说明。
func TestTransferExportShape(t *testing.T) {
	ensureTransferDB(t)
	doc := TransferExport()
	if strings.Compare(doc.Kind, settingsdata.TransferKind) != 0 || doc.Version != settingsdata.TransferVersion {
		t.Fatalf("配置包标识/版本不符: %q v%d", doc.Kind, doc.Version)
	}
	if doc.ExportedAt <= 0 || strings.Compare(doc.PanelVersion, ``) == 0 {
		t.Fatalf("导出元信息缺失: %+v", doc)
	}
	if doc.Settings.Access == nil || doc.Settings.DNS == nil || doc.Settings.LoginBg == nil ||
		doc.Settings.TimeSync == nil || doc.Settings.ImageMirror == nil {
		t.Fatalf("导出包应包含全部可迁移项: %+v", doc.Settings)
	}
	if len(doc.Excluded) == 0 {
		t.Fatal("必须回显「不导出什么」，避免用户以为导全了")
	}
	if len(doc.Settings.TimeSync.Servers) == 0 {
		t.Fatal("时间同步应带出 NTP 服务器列表")
	}
}
