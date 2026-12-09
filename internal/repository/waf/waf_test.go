package waf

import (
	"path/filepath"
	"strings"
	"testing"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "waf.db")})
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

func TestWafSetting(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 空表：返回缺省结构（不落库）
	s, err := repo.GetSetting()
	if err != nil || s.Id != 1 {
		t.Fatalf("GetSetting 缺省异常: %v %+v", err, s)
	}

	// SaveSetting：主键恒为 1
	s.Enabled = wafdata.FlagOn
	s.Mode = wafdata.ModeBlock
	if err := repo.SaveSetting(s); err != nil {
		t.Fatalf("SaveSetting 失败: %v", err)
	}
	got, err := repo.GetSetting()
	if err != nil || strings.Compare(got.Enabled, wafdata.FlagOn) != 0 || strings.Compare(got.Mode, wafdata.ModeBlock) != 0 {
		t.Fatalf("保存后读取异常: %v %+v", err, got)
	}
}

func TestWafCustomRules(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*wafdata.WafCustomRule{
		{Name: "block-admin", Rule: `SecRule REQUEST_URI "@contains /admin" "id:1,deny"`, Enabled: wafdata.FlagOn},
		{Name: "log-post", Rule: `SecRule REQUEST_METHOD "@streq POST" "id:2,log"`, Enabled: wafdata.FlagOff},
	}
	for _, m := range rows {
		if err := repo.CreateCustomRule(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
			t.Fatalf("CreateCustomRule 未回填主键/时间戳: %+v", m)
		}
	}

	// 分页
	found, total, err := repo.ListCustomRules(&wafdata.WafRuleQuery{Page: 1, PageSize: 1})
	if err != nil || len(found) != 1 || total != 2 {
		t.Fatalf("ListCustomRules 分页异常: %d/%d %v", len(found), total, err)
	}

	// 按启用筛选
	if _, total, err := repo.ListCustomRules(&wafdata.WafRuleQuery{Page: 1, PageSize: 10, Enabled: wafdata.FlagOn}); err != nil || total != 1 {
		t.Fatalf("按启用筛选异常: %d %v", total, err)
	}

	// Get / Update
	got, err := repo.GetCustomRule(rows[0].Id)
	if err != nil || strings.Compare(got.Rule, rows[0].Rule) != 0 {
		t.Fatalf("GetCustomRule 异常: %v %+v", err, got)
	}
	got.Enabled = wafdata.FlagOff
	if err := repo.UpdateCustomRule(got); err != nil {
		t.Fatalf("UpdateCustomRule 失败: %v", err)
	}
	got, _ = repo.GetCustomRule(rows[0].Id)
	if strings.Compare(got.Enabled, wafdata.FlagOff) != 0 {
		t.Fatalf("UpdateCustomRule 未生效: %+v", got)
	}

	if n, err := repo.CountCustomRules(); err != nil || n != 2 {
		t.Fatalf("CountCustomRules 异常: %d %v", n, err)
	}

	if err := repo.DeleteCustomRule(rows[1].Id); err != nil {
		t.Fatalf("DeleteCustomRule 失败: %v", err)
	}
	if n, _ := repo.CountCustomRules(); n != 1 {
		t.Fatalf("删除后应剩 1 条，实际 %d", n)
	}
}

func TestWafSiteRules(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 未绑定：返回 nil
	m, err := repo.GetSiteRule("site-1")
	if err != nil || m != nil {
		t.Fatalf("未绑定应返回 (nil,nil): %v %+v", err, m)
	}

	// 保存（新建）
	if err := repo.SaveSiteRule(&wafdata.WafSiteRule{SiteUuid: "site-1", Enabled: wafdata.FlagOn, Mode: wafdata.ModeDetect}); err != nil {
		t.Fatalf("SaveSiteRule 失败: %v", err)
	}
	got, err := repo.GetSiteRule("site-1")
	if err != nil || got == nil || strings.Compare(got.Enabled, wafdata.FlagOn) != 0 {
		t.Fatalf("保存后读取异常: %v %+v", err, got)
	}

	// 再次保存（同 uuid upsert，不新增行）
	got.Mode = wafdata.ModeBlock
	if err := repo.SaveSiteRule(got); err != nil {
		t.Fatalf("SaveSiteRule(更新) 失败: %v", err)
	}
	rows, err := repo.ListSiteRules()
	if err != nil || len(rows) != 1 || strings.Compare(rows[0].Mode, wafdata.ModeBlock) != 0 {
		t.Fatalf("upsert 应只有一行: %d %v %+v", len(rows), err, rows)
	}
}
