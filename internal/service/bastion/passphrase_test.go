// passphrase_test.go 私钥口令读取：加密入库后可解出原文、未设置返回空、
// 主机不存在返回 ErrNotFound。
package bastion

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newPassphraseEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "passphrase.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

func TestHostPassphrase(t *testing.T) {
	newPassphraseEnv(t)
	in := &HostInput{
		Name: "n1", Host: "10.0.0.9", Username: "root", AuthType: "key",
		PrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----", Passphrase: "secret-pass",
	}
	view, err := BastionHostCreate(in)
	if err != nil {
		t.Fatalf("创建主机失败: %v", err)
	}

	// 已托管口令：解密回原文
	got, err := BastionHostPassphrase(view.Uuid)
	if err != nil {
		t.Fatalf("读取口令失败: %v", err)
	}
	if strings.Compare(got, "secret-pass") != 0 {
		t.Fatalf("口令解密结果 = %q，期望原文", got)
	}

	// 未设置口令：返回空串
	in2 := &HostInput{Name: "n2", Host: "10.0.0.10", Username: "root", AuthType: "key", PrivateKey: "key-body"}
	view2, err := BastionHostCreate(in2)
	if err != nil {
		t.Fatalf("创建无口令主机失败: %v", err)
	}
	got2, err := BastionHostPassphrase(view2.Uuid)
	if err != nil {
		t.Fatalf("读取未设置口令失败: %v", err)
	}
	if strings.Compare(got2, ``) != 0 {
		t.Fatalf("未设置口令应返回空串，实际 %q", got2)
	}

	// 主机不存在
	if _, err := BastionHostPassphrase(`no-such-uuid`); !errIsNotFound(err) {
		t.Fatalf("主机不存在应返回 ErrNotFound，实际 %v", err)
	}
}

func errIsNotFound(err error) bool {
	return err != nil && err == ErrNotFound
}
