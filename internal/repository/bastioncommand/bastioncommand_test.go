package bastioncommand

import (
	"path/filepath"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "bastioncommand.db")})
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

func TestCommandRules(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if n, err := repo.CountRules(); err != nil || n != 0 {
		t.Fatalf("初始规则数异常: %d %v", n, err)
	}

	// 播种：重复执行跳过已存在项
	seeds := []*bastiondata.CommandRule{
		{Cmd: "rm -rf", Match: bastiondata.MatchContains, Enable: true, Builtin: true},
		{Cmd: `(?i)shutdown`, Match: bastiondata.MatchRegex, Enable: true, Builtin: true},
	}
	for i := 0; i < 2; i++ {
		if err := repo.SeedRules(seeds); err != nil {
			t.Fatalf("SeedRules 失败: %v", err)
		}
	}
	if n, err := repo.CountRules(); err != nil || n != 2 {
		t.Fatalf("播种后规则数应为 2: %d %v", n, err)
	}

	custom := &bastiondata.CommandRule{Cmd: "mkfs", Match: bastiondata.MatchContains, Enable: false}
	if err := repo.CreateRule(custom); err != nil {
		t.Fatalf("CreateRule 失败: %v", err)
	}
	if custom.Id == 0 || custom.Created == 0 || custom.Updated == 0 {
		t.Fatalf("CreateRule 未回填主键/时间戳: %+v", custom)
	}

	all, err := repo.ListRules()
	if err != nil || len(all) != 3 {
		t.Fatalf("ListRules 异常: %d %v", len(all), err)
	}
	enabled, err := repo.EnabledRules()
	if err != nil || len(enabled) != 2 {
		t.Fatalf("EnabledRules 异常: %d %v", len(enabled), err)
	}

	got, err := repo.GetRule(custom.Id)
	if err != nil || strings.Compare(got.Cmd, "mkfs") != 0 {
		t.Fatalf("GetRule 异常: %v %+v", err, got)
	}
	got.Enable = true
	got.Remark = "高危命令"
	if err := repo.UpdateRule(got); err != nil {
		t.Fatalf("UpdateRule 失败: %v", err)
	}
	got, _ = repo.GetRule(custom.Id)
	if !got.Enable || strings.Compare(got.Remark, "高危命令") != 0 {
		t.Fatalf("UpdateRule 未生效: %+v", got)
	}

	if err := repo.DeleteRule(custom.Id); err != nil {
		t.Fatalf("DeleteRule 失败: %v", err)
	}
	if n, _ := repo.CountRules(); n != 2 {
		t.Fatalf("删除后应剩 2 条，实际 %d", n)
	}
}

func TestCommandHits(t *testing.T) {
	newTestEnv(t)
	repo := New()

	blocked := true
	rows := []*bastiondata.CommandHit{
		{SessionId: "s1", Username: "admin", HostUuid: "h1", Command: "rm -rf /tmp/x", Blocked: blocked, RuleId: 1, RuleCmd: "rm -rf", Created: 1000},
		{SessionId: "s1", Username: "ops", HostUuid: "h2", Command: "ls -la", Created: 2000},
		{SessionId: "s2", Username: "admin", HostUuid: "h1", Command: "sudo shutdown -h now", Blocked: blocked, Created: 3000},
	}
	for _, m := range rows {
		if err := repo.CreateHit(m); err != nil {
			t.Fatalf("CreateHit 失败: %v", err)
		}
		if m.Id == 0 {
			t.Fatalf("CreateHit 未回填主键")
		}
	}

	q := &bastiondata.CommandQuery{Page: 1, Size: 2}
	found, total, err := repo.ListHits(q)
	if err != nil || len(found) != 2 || total != 3 {
		t.Fatalf("ListHits 分页异常: %d/%d %v", len(found), total, err)
	}
	if strings.Compare(found[0].Command, "sudo shutdown -h now") != 0 {
		t.Fatalf("ListHits 应按 id 倒序")
	}

	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{SessionId: "s1", Page: 1, Size: 10}); err != nil || total != 2 {
		t.Fatalf("按会话过滤异常: %d %v", total, err)
	}
	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{Username: "admin", Page: 1, Size: 10}); err != nil || total != 2 {
		t.Fatalf("按用户过滤异常: %d %v", total, err)
	}
	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{HostUuid: "h2", Page: 1, Size: 10}); err != nil || total != 1 {
		t.Fatalf("按主机过滤异常: %d %v", total, err)
	}
	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{Blocked: &blocked, Page: 1, Size: 10}); err != nil || total != 2 {
		t.Fatalf("按拦截过滤异常: %d %v", total, err)
	}
	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{From: 1500, To: 2500, Page: 1, Size: 10}); err != nil || total != 1 {
		t.Fatalf("按时间区间过滤异常: %d %v", total, err)
	}
	if _, total, err := repo.ListHits(&bastiondata.CommandQuery{Keyword: "shutdown", Page: 1, Size: 10}); err != nil || total != 1 {
		t.Fatalf("按关键字过滤异常: %d %v", total, err)
	}

	// SessionHits：按会话回看，limit 兜底
	hits, err := repo.SessionHits("s1", 10)
	if err != nil || len(hits) != 2 || strings.Compare(hits[0].Command, "rm -rf /tmp/x") != 0 {
		t.Fatalf("SessionHits 异常: %d %v", len(hits), err)
	}
	if hits, err = repo.SessionHits("s1", 0); err != nil || len(hits) != 2 {
		t.Fatalf("SessionHits(limit<=0) 异常: %d %v", len(hits), err)
	}
}
