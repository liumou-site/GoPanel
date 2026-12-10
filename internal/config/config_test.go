package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFileUsesEnv(t *testing.T) {
	t.Setenv("GOPANEL_SERVER_PORT", "18080")
	t.Setenv("GOPANEL_DB_TYPE", "sqlite")
	t.Setenv(EnvDBDatabase, filepath.Join(t.TempDir(), "gopanel.db"))

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("文件缺失不应报错: %v", err)
	}
	if cfg.Server.Port != 18080 {
		t.Fatalf("GOPANEL_SERVER_PORT 未生效: %d", cfg.Server.Port)
	}
	if strings.Compare(cfg.DB.Type, "sqlite") != 0 {
		t.Fatalf("GOPANEL_DB_TYPE 未生效: %q", cfg.DB.Type)
	}
	if strings.Compare(cfg.DB.Database, "") == 0 {
		t.Fatalf("GOPANEL_DB_DATABASE 未生效: %q", cfg.DB.Database)
	}
}

func TestLoadFileThenEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "[server]\nport = 12395\n\n[db]\ntype = \"sqlite\"\ndatabase = \"file.db\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// 环境变量优先于配置文件
	t.Setenv("GOPANEL_SERVER_PORT", "19999")
	t.Setenv(EnvDBDatabase, "/data/override.db")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.Port != 19999 {
		t.Fatalf("环境变量应覆盖文件端口: %d", cfg.Server.Port)
	}
	if strings.Compare(cfg.DB.Database, "/data/override.db") != 0 {
		t.Fatalf("GOPANEL_DB_DATABASE 应覆盖 db.database: %q", cfg.DB.Database)
	}
}

// 历史 install.sh 生成的配置写 [db].file 而非 [db].database：旧键必须被识别，
// 否则路径被静默忽略、回退到相对默认 data/gopanel.db——服务靠 systemd 工作
// 目录碰巧读对，-rp 等排障命令在其它目录执行会读到空库（报「未找到任何用户」）。
func TestLoadLegacyDBFileKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	legacyFile := filepath.Join(dir, "legacy.db")
	content := "[server]\nport = 12395\n\n[db]\ntype = \"sqlite\"\nfile = \"" + legacyFile + "\"\nprefix = \"\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPANEL_DB_DATABASE", "")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.DB.Database, legacyFile) != 0 {
		t.Fatalf("[db].file 应映射为数据文件路径: got %q, want %q", cfg.DB.Database, legacyFile)
	}
}

// database 显式配置时优先于历史 file 键，两者不得互相覆盖。
func TestLoadDBFileIgnoredWhenDatabaseSet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "[db]\ntype = \"sqlite\"\ndatabase = \"/data/real.db\"\nfile = \"/data/legacy.db\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPANEL_DB_DATABASE", "")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if strings.Compare(cfg.DB.Database, "/data/real.db") != 0 {
		t.Fatalf("database 应优先于 file: got %q", cfg.DB.Database)
	}
}

func TestLoadDefaultsWhenNothingSet(t *testing.T) {
	t.Setenv("GOPANEL_SERVER_PORT", "")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if cfg.Server.Port != DefaultPort {
		t.Fatalf("默认端口 = %d, want %d", cfg.Server.Port, DefaultPort)
	}
}

// 连接串与摘要日志必须脱敏
func TestRedaction(t *testing.T) {
	pg := DB{Type: "postgres", Host: "127.0.0.1", User: "u", Password: "sup3rsecret", Database: "d"}
	dsn := RedactDSN(pg.DSN())
	if strings.Contains(dsn, "sup3rsecret") {
		t.Fatalf("PostgreSQL DSN 未脱敏: %s", dsn)
	}
	mysqlDSN := RedactDSN(DB{Type: "mysql", Password: "sup3rsecret", User: "u", Database: "d"}.DSN())
	if strings.Contains(mysqlDSN, "sup3rsecret") {
		t.Fatalf("MySQL DSN 未脱敏: %s", mysqlDSN)
	}
	if s := pg.Summary(); strings.Contains(s, "sup3rsecret") {
		t.Fatalf("连接摘要未脱敏: %s", s)
	}
	if strings.Compare(MaskSecret(""), "(empty)") != 0 {
		t.Fatalf("空密码应标记 empty: %q", MaskSecret(""))
	}
}

// 启动自检环境变量快照：覆盖列表中的变量，密码只暴露长度
func TestEnvSnapshotMasksSecrets(t *testing.T) {
	t.Setenv("GOPANEL_DB_TYPE", "postgres")
	t.Setenv("GOPANEL_DB_PASSWORD", "sup3rsecret")

	found := 0
	for _, item := range EnvSnapshot() {
		switch item.Key {
		case "GOPANEL_DB_TYPE":
			found++
			if strings.Compare(item.Value, "postgres") != 0 || !item.Set {
				t.Fatalf("GOPANEL_DB_TYPE 快照错误: %+v", item)
			}
		case "GOPANEL_DB_PASSWORD":
			found++
			if strings.Contains(item.Value, "sup3rsecret") {
				t.Fatalf("密码未脱敏: %+v", item)
			}
		case "GOPANEL_DB_DATABASE":
			found++
			if item.Set || strings.Compare(item.Value, "(unset)") != 0 {
				t.Fatalf("未设置变量应标记 (unset): %+v", item)
			}
		}
	}
	if found != 3 {
		t.Fatalf("快照缺少关键变量，命中 %d 项", found)
	}
}

// 配置摘要包含配置文件与端口
func TestConfigSummary(t *testing.T) {
	t.Setenv("GOPANEL_SERVER_PORT", "18081")
	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.toml"))
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	summary := cfg.Summary()
	for _, want := range []string{"server.port=18081", "type=", "config="} {
		if !strings.Contains(summary, want) {
			t.Fatalf("摘要缺少 %q: %s", want, summary)
		}
	}
	if cfg.ConfigFound {
		t.Fatal("配置文件不存在时 ConfigFound 应为 false")
	}
}

// install_dir 是顶层键：配置文件可读取，环境变量优先，相对路径拒绝启动
func TestLoadInstallDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	want := filepath.Join(dir, `install`)
	content := "install_dir = \"" + want + string(filepath.Separator) + `"`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvInstallDir, "")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载 install_dir 失败: %v", err)
	}
	if strings.Compare(cfg.InstallDir, want) != 0 {
		t.Fatalf("install_dir = %q, want %q", cfg.InstallDir, want)
	}

	envDir := t.TempDir()
	t.Setenv(EnvInstallDir, envDir)
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf("环境变量覆盖失败: %v", err)
	}
	if strings.Compare(cfg.InstallDir, envDir) != 0 {
		t.Fatalf("GOPANEL_INSTALL_DIR 未生效: %q", cfg.InstallDir)
	}

	t.Setenv(EnvInstallDir, `relative/install`)
	if _, err := Load(path); err == nil {
		t.Fatal("相对的 install_dir 应被拒绝")
	}
}
