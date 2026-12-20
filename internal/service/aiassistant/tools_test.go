package aiassistant

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupToolsEnv 准备隔离 SQLite 库并打开两个数据工具开关。
func setupToolsEnv(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "ai-tools.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	t.Cleanup(func() {
		SetInvoker(nil)
		store.SetDefault(nil)
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	on := true
	svc := NewService()
	if _, err = svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{
		DBQueryEnabled: &on, APIQueryEnabled: &on,
	}); err != nil {
		t.Fatalf("开启工具权限失败: %v", err)
	}
	return svc
}

func TestSanitizeSQL(t *testing.T) {
	cases := []struct {
		sql  string
		want string // 非空表示期望包含该片段；空表示期望被拒绝
	}{
		{`SELECT id, name FROM reverse_proxy`, `LIMIT`}, // 自动补 LIMIT
		{`select 1`, `LIMIT`},
		{"SELECT /* 块 */ 1 -- 行注释", `SELECT`},
		{"# 注释\nSELECT 1", `SELECT`},
		{`WITH t AS (SELECT 1 AS v) SELECT v FROM t`, `LIMIT`},
		{`UPDATE reverse_proxy SET name = 'x'`, ``},
		{`DELETE FROM certificate`, ``},
		{`DROP TABLE reverse_proxy`, ``},
		{`ATTACH DATABASE '/tmp/x.db' AS x`, ``},
		{`SELECT 1; DROP TABLE reverse_proxy`, ``},
		{`SELECT * INTO OUTFILE '/tmp/a' FROM reverse_proxy`, ``},
		{`SELECT load_file('/etc/passwd')`, ``},
		{``, ``},
	}
	for _, tc := range cases {
		stmt, err := sanitizeSQL(tc.sql)
		if strings.Compare(tc.want, ``) == 0 {
			if err == nil {
				t.Fatalf(`应拒绝 %q，实际放行为 %q`, tc.sql, stmt)
			}
			continue
		}
		if err != nil {
			t.Fatalf(`应放行 %q，实际拒绝：%v`, tc.sql, err)
		}
		if !strings.Contains(strings.ToUpper(stmt), tc.want) {
			t.Fatalf(`%q 处理结果缺 %q：%q`, tc.sql, tc.want, stmt)
		}
	}
}

func TestDBQueryExecution(t *testing.T) {
	svc := setupToolsEnv(t)
	result, err := svc.DBQuery(`SELECT id FROM reverse_proxy LIMIT 3`)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(result.Columns) == 0 || result.RowCount != len(result.Rows) {
		t.Fatalf("查询结果异常: cols=%v rows=%d", result.Columns, len(result.Rows))
	}
}

func TestDBQueryDisabled(t *testing.T) {
	svc := setupToolsEnv(t)
	off := false
	if _, err := svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{DBQueryEnabled: &off}); err != nil {
		t.Fatalf("关闭开关失败: %v", err)
	}
	if _, err := svc.DBQuery(`SELECT 1`); err == nil {
		t.Fatal("开关关闭时应拒绝查询")
	}
}

func TestSanitizeAPIPath(t *testing.T) {
	cases := []struct {
		path  string
		want  string // 期望的规范化路径；空表示拒绝
		fatal string
	}{
		{`/api/dashboard/summary`, `/api/dashboard/summary`, ``},
		{`/api/proxy/list?page=1&size=20`, `/api/proxy/list?page=1&size=20`, ``},
		{`/api/mcp`, ``, `受限`},
		{`/api/ai/tools/settings`, ``, `受限`},
		{`/api/manager/file/content?path=/etc/passwd`, ``, `受限`},
		{`/api/certificate/1/download`, ``, `受限`},
		{`/api/ssh/private-keys/nginx`, ``, `受限`},
		{`https://evil.example.com/api/x`, ``, `仅允许`},
		{`/etc/passwd`, ``, `仅允许`},
		{``, ``, ``},
	}
	for _, tc := range cases {
		got, err := sanitizeAPIPath(tc.path)
		if strings.Compare(tc.want, ``) == 0 {
			if err == nil {
				t.Fatalf(`应拒绝 %q，实际放行为 %q`, tc.path, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf(`应放行 %q，实际拒绝：%v`, tc.path, err)
		}
		if strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`%q 规范化结果期望 %q，实际 %q`, tc.path, tc.want, got)
		}
	}
}

func TestAPIRequestInvoke(t *testing.T) {
	svc := setupToolsEnv(t)
	SetInvoker(func(r *http.Request) (int, []byte) {
		return http.StatusOK, []byte(`{"code":200,"data":{"proxies":1}}`)
	})
	result, err := svc.APIRequest(`admin`, `/api/dashboard/summary`)
	if err != nil {
		t.Fatalf("接口调用失败: %v", err)
	}
	if result.Status != http.StatusOK || !strings.Contains(result.Body, `proxies`) {
		t.Fatalf("调用结果异常: %+v", result)
	}
}

func TestToolDefsFollowSwitches(t *testing.T) {
	svc := setupToolsEnv(t)
	if got := len(svc.ToolDefs()); got != 2 {
		t.Fatalf("仅开 db/api 时期望 2 个工具，实际 %d", got)
	}
	on := true
	if _, err := svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{LogsViewEnabled: &on}); err != nil {
		t.Fatalf("开启日志查看失败: %v", err)
	}
	if got := len(svc.ToolDefs()); got != 5 {
		t.Fatalf("开日志查看后期望 5 个工具，实际 %d", got)
	}
	off := false
	if _, err := svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{
		DBQueryEnabled: &off, APIQueryEnabled: &off, LogsViewEnabled: &off,
	}); err != nil {
		t.Fatalf("关闭开关失败: %v", err)
	}
	if got := svc.ToolDefs(); len(got) != 0 {
		t.Fatalf("全关时期望 0 个工具，实际 %d", len(got))
	}
}

// TestViewToolsGuardAndRun 日志/通知工具：开关关闭拒绝；开启后可读取（空库返回空列表）。
func TestViewToolsGuardAndRun(t *testing.T) {
	svc := setupToolsEnv(t)
	off := false
	if _, err := svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{LogsViewEnabled: &off}); err != nil {
		t.Fatalf("关闭日志查看失败: %v", err)
	}
	if _, err := svc.AppLogs(``, 0); err == nil {
		t.Fatal("日志查看关闭时应拒绝")
	}
	if _, err := svc.Notifications(``, false, 0); err == nil {
		t.Fatal("通知查看关闭时应拒绝")
	}
	if _, err := svc.ContainerLogs(`web`, 0, ``); err == nil {
		t.Fatal("容器日志查看关闭时应拒绝")
	}
	on := true
	if _, err := svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{LogsViewEnabled: &on}); err != nil {
		t.Fatalf("开启日志查看失败: %v", err)
	}
	tasks, err := svc.AppLogs(``, 0)
	if err != nil {
		t.Fatalf("任务列表读取失败: %v", err)
	}
	if _, ok := tasks.(map[string]any); !ok {
		t.Fatalf("任务列表返回类型异常: %T", tasks)
	}
	notifies, err := svc.Notifications(``, false, 5)
	if err != nil {
		t.Fatalf("通知读取失败: %v", err)
	}
	if _, ok := notifies.(map[string]any); !ok {
		t.Fatalf("通知返回类型异常: %T", notifies)
	}
}
