package app

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

func TestPrepareDBPasswordSQLiteNoPrompt(t *testing.T) {
	cfg := &config.Config{DB: config.DB{Type: "sqlite", Database: "/tmp/x.db", Password: "keep-me"}}
	if err := prepareDBPassword(cfg); err != nil {
		t.Fatalf("sqlite 不应要求输入密码: %v", err)
	}
	if cfg.DB.Password != "keep-me" {
		t.Fatal("sqlite 分支不应改写密码字段")
	}
}

func TestPrepareDBPasswordNonSQLiteRequiresTerminal(t *testing.T) {
	for _, typ := range []string{"mysql", "mariadb", "postgres", "postgresql"} {
		cfg := &config.Config{DB: config.DB{
			Type: typ, Host: "db.example.com", Port: 3306, User: "root", Database: "app", Password: "from-config",
		}}
		err := prepareDBPassword(cfg)
		if err == nil || !strings.Contains(err.Error(), "终端") {
			t.Fatalf("%s: 期望终端输入错误，实际 %v", typ, err)
		}
		if cfg.DB.Password != "from-config" {
			t.Fatalf("%s: 未输入密码前不应改写配置密码", typ)
		}
	}
}
