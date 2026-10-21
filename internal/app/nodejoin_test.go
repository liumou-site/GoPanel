package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
	nodeagentsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodeagent"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// TestParseArgsNodeJoin 接入命令的参数解析：
// 只接受 `=` 传值；写成空格分隔时必须被识别为「用法错误」而不是静默忽略。
func TestParseArgsNodeJoin(t *testing.T) {
	opts := parseArgs([]string{`-node-join=http://10.0.0.1:12395`})
	if opts.nodeJoin != `http://10.0.0.1:12395` {
		t.Fatalf("参数解析错误: %+v", opts)
	}
	if !nodeJoinRequested(opts) || opts.nodeJoinInvalid {
		t.Fatalf("应识别为接入请求且无用法错误: %+v", opts)
	}

	// 裸写（空格分隔）：地址含冒号与斜杠，只能 `=` 传值 —— 必须报用法错误
	bare := parseArgs([]string{`-node-join`, `http://10.0.0.1:12395`})
	if !bare.nodeJoinInvalid {
		t.Fatal("裸 -node-join 应被标记为用法错误")
	}
	if nodeJoinRequested(bare) {
		t.Fatal("裸写不应构成接入请求（否则会带着空参数往下走）")
	}

	// -node-address 可选：显式指定主节点访问本机的地址
	withAddr := parseArgs([]string{`-node-join=http://10.0.0.1:12395`, `-node-address=http://10.0.0.2:12395`})
	if withAddr.nodeJoinAddress != `http://10.0.0.2:12395` {
		t.Fatalf("-node-address 解析错误: %+v", withAddr)
	}
	if !nodeJoinRequested(withAddr) {
		t.Fatal("带两个参数应构成接入请求")
	}

	// 只给 -node-address：同样构成请求（缺 join，由命令层报用法错误）
	onlyAddr := parseArgs([]string{`-node-address=http://10.0.0.2:12395`})
	if !nodeJoinRequested(onlyAddr) {
		t.Fatal("只给 -node-address 也应构成接入请求")
	}
	// 裸写 -node-address（缺值）：用法错误
	if !parseArgs([]string{`-node-address`}).nodeJoinInvalid {
		t.Fatal("裸 -node-address 应被标记为用法错误")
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
		if got := secret.KeyFilePath(); got != anchored {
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
	if err != nil || masterURL != masterSrv.URL {
		t.Fatalf("应记住规范化后的主节点地址，实际 %q (err=%v)", masterURL, err)
	}
	view, err := svc.Self()
	if err != nil {
		t.Fatalf("读取接入状态失败: %v", err)
	}
	if view.ApplyUuid != `apply-1` || view.ApplyStatus != `pending` {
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
