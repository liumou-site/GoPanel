package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	nodeagentsvc "cnb.cool/liumou178/GoPanel/internal/service/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestNodeJoinRequested 接入请求的触发判定（参数解析测试在仓库根 cli_test.go：
// 传参是入口 main.go 的职责，测试跟随实现；本文件只测 Options 消费侧）。
func TestNodeJoinRequested(t *testing.T) {
	if !nodeJoinRequested(Options{NodeJoin: `http://10.0.0.1:12395`}) {
		t.Fatal("-node-join 应构成接入请求")
	}
	if !nodeJoinRequested(Options{NodeJoinAddress: `http://10.0.0.2:12395`}) {
		t.Fatal("只给 -node-address 也应构成接入请求（缺 join 由命令层报用法错误）")
	}
	if nodeJoinRequested(Options{}) {
		t.Fatal("未传任何接入参数不应触发")
	}
}

// TestAnchorKeyFilePath 主密钥路径重锚：
// 缺失时**必须报错而不是新建**；安装目录下存在时按安装目录生效。
//
// 关键点：secret 在「无环境变量 + 无密钥文件」时会自动生成新密钥，而接入
// 命令用它加密的申请凭据服务端解不开 —— 表现为「申请成功、审批后领不到 Key」。
func TestAnchorKeyFilePath(t *testing.T) {
	// 相对路径才是真实默认值（data/master.key），绝对路径属于显式配置、不重锚
	const relKey = `data/no-such-master.key`

	t.Run("缺失时报错且不新建", func(t *testing.T) {
		t.Setenv(secret.EnvKey, ``)
		dir := t.TempDir()
		restoreProbe := stubExecutableDir(dir)
		secret.SetKeyFile(relKey)
		t.Cleanup(func() {
			restoreProbe()
			secret.SetKeyFile(secret.DefaultKeyFile)
		})

		if err := anchorKeyFilePath(); err == nil {
			t.Fatal("找不到主密钥文件时应报错")
		}
		if _, err := os.Stat(filepath.Join(dir, relKey)); err == nil {
			t.Fatal("不应创建新的主密钥文件")
		}
	})

	t.Run("安装目录下存在时重锚生效", func(t *testing.T) {
		t.Setenv(secret.EnvKey, ``)
		dir := t.TempDir()
		restoreProbe := stubExecutableDir(dir)
		secret.SetKeyFile(relKey)
		t.Cleanup(func() {
			restoreProbe()
			secret.SetKeyFile(secret.DefaultKeyFile)
		})

		anchored := filepath.Join(dir, relKey)
		if err := os.MkdirAll(filepath.Dir(anchored), 0o700); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
		if err := os.WriteFile(anchored, []byte(`key-material`), 0o600); err != nil {
			t.Fatalf("写密钥文件失败: %v", err)
		}
		if err := anchorKeyFilePath(); err != nil {
			t.Fatalf("安装目录下存在密钥文件时应重锚成功，实际 %v", err)
		}
		if got := secret.KeyFilePath(); strings.Compare(got, anchored) != 0 {
			t.Fatalf("密钥文件路径应重锚为 %q，实际 %q", anchored, got)
		}
	})
}

// stubExecutableDir 替换可执行文件目录探测（返回还原函数）。
func stubExecutableDir(dir string) func() {
	prev := executableDirProbe
	executableDirProbe = func() string { return dir }
	return func() { executableDirProbe = prev }
}

// TestRunNodeJoin 接入命令核心链路：记住主节点地址，并向主节点提交申请
// （申请标识与凭据走请求体，此时还没有任何 API Key）。
func TestRunNodeJoin(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-app-nodejoin-test-key`)
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "gopanel.db"))
	cfg := &config.Config{DB: config.DB{Type: "sqlite", Database: dbPath}}
	// 先建表再关掉连接：接入命令只写数据、不负责建表（同 -rp），
	// 表已存在才是它的正常运行前提
	openTestDB(t, cfg)()

	master := &fakeJoinMaster{}
	masterSrv := httptest.NewServer(master)
	t.Cleanup(masterSrv.Close)

	if code := runNodeJoin(cfg, nodeJoinOptions{master: masterSrv.URL + `/`}); code != 0 {
		t.Fatalf("接入申请应成功，退出码 %d", code)
	}

	// 命令会打开并关闭自己的连接（CLI 一次性进程语义），校验时另开一条连接读同一份库
	defer openTestDB(t, cfg)()
	svc := nodeagentsvc.New()
	masterURL, err := svc.Master()
	if err != nil || strings.Compare(masterURL, masterSrv.URL) != 0 {
		t.Fatalf("应记住规范化后的主节点地址，实际 %q (err=%v)", masterURL, err)
	}
	view, err := svc.Self()
	if err != nil {
		t.Fatalf("读取接入状态失败: %v", err)
	}
	if strings.Compare(view.ApplyUuid, `apply-1`) != 0 || strings.Compare(view.ApplyStatus, `pending`) != 0 {
		t.Fatalf("应记录申请 ID 与待审批状态: %+v", view)
	}
	if view.Configured {
		t.Fatal("审批通过前不应视为已接入")
	}

	master.mu.Lock()
	report := master.report
	master.mu.Unlock()
	if report[`request_id`] == nil || report[`secret`] == nil {
		t.Fatalf("申请请求应带本机生成的标识与凭据: %+v", report)
	}
	if report[`hostname`] == nil {
		t.Fatalf("申请请求应自报主机名: %+v", report)
	}

	// 地址非法：报失败且不写入
	if code := runNodeJoin(cfg, nodeJoinOptions{master: `10.0.0.1:12395`}); code == 0 {
		t.Fatal("非法地址应返回非零退出码")
	}
}

// fakeJoinMaster 假主节点：只受理 /api/agent/apply，回统一信封。
type fakeJoinMaster struct {
	mu     sync.Mutex
	report map[string]any
}

func (f *fakeJoinMaster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	f.mu.Lock()
	_ = json.Unmarshal(body, &f.report)
	f.mu.Unlock()
	w.Header().Set(`Content-Type`, `application/json`)
	_, _ = w.Write([]byte(`{"code":200,"data":{"uuid":"apply-1","status":"pending"}}`))
}

// openTestDB 打开测试库、建表并设为默认；返回关闭函数。
func openTestDB(t *testing.T, cfg *config.Config) func() {
	t.Helper()
	db, err := store.Open(cfg.DB)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	store.SetDefault(db)
	return func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}
}
