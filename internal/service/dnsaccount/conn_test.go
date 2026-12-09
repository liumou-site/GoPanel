// conn_test.go 连接状态检测、状态落库与定时设置（探测实现为注入桩，不发起网络请求）。
package dnsaccount

import (
	"context"
	"errors"
	"strings"
	"testing"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
)

// saveAccount 落库一个账号并返回实体（凭据加密，供 Resolve 解密）。
func saveAccount(t *testing.T, s *Service, in *Input) *dnsaccountdata.Account {
	t.Helper()
	view, err := s.Create(in)
	if err != nil {
		t.Fatalf("创建账号失败: %v", err)
	}
	m, err := s.load(view.Uuid)
	if err != nil {
		t.Fatalf("读取账号失败: %v", err)
	}
	return m
}

func TestCheckAccountRecordsStatus(t *testing.T) {
	newTestDB(t)
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		if strings.Compare(cred.Provider, dnsaccountdata.ProviderCloudflare) != 0 {
			t.Fatalf("应收到解密后的凭据: %+v", cred)
		}
		return nil
	})
	s := NewService()
	m := saveAccount(t, s, &Input{
		Name: "cf", Provider: dnsaccountdata.ProviderCloudflare, APIToken: "tok-1",
	})

	res := s.checkAccount(context.Background(), m)
	if !res.OK || strings.Compare(res.Message, `连接成功`) != 0 || strings.Compare(res.Uuid, m.Uuid) != 0 {
		t.Fatalf("检测结果错误: %+v", res)
	}

	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		return errors.New("无效令牌 (9109)")
	})
	res = s.checkAccount(context.Background(), m)
	if res.OK || strings.Compare(res.Message, "无效令牌 (9109)") != 0 {
		t.Fatalf("失败结果错误: %+v", res)
	}
}

// CheckOne 应把结果回写状态字段，且不覆盖凭据。
func TestCheckOnePersistsStatus(t *testing.T) {
	newTestDB(t)
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error { return nil })
	s := NewService()
	m := saveAccount(t, s, &Input{
		Name: "cf", Provider: dnsaccountdata.ProviderCloudflare, APIToken: "tok-1",
	})

	if _, err := s.CheckOne(context.Background(), m.Uuid); err != nil {
		t.Fatalf("检测失败: %v", err)
	}
	view, err := s.Get(m.Uuid)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if strings.Compare(view.ConnStatus, dnsaccountdata.ConnStatusOK) != 0 || view.ConnChecked == 0 || !view.HasToken {
		t.Fatalf("状态未正确落库: %+v", view)
	}
	if _, err := s.CheckOne(context.Background(), "not-exist"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("未知账号应返回 ErrNotFound: %v", err)
	}
}

// 停用账号不发起探测，直接按失败记录，避免无谓消耗 API 配额。
func TestCheckAccountDisabledSkips(t *testing.T) {
	called := false
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		called = true
		return nil
	})
	s := NewService()
	res := s.checkAccount(context.Background(), &dnsaccountdata.Account{
		Uuid: "u-off", Provider: dnsaccountdata.ProviderCloudflare, Enabled: `off`,
	})
	if called {
		t.Fatal("停用账号不应发起探测")
	}
	if res.OK || strings.Compare(res.Message, ``) == 0 {
		t.Fatalf("停用账号应记为失败并给出原因: %+v", res)
	}
}

// 全部检测（串行）：逐个回写并汇总连通/失败数。
func TestCheckAll(t *testing.T) {
	newTestDB(t)
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error { return nil })
	s := NewService()
	saveAccount(t, s, &Input{Name: "cf-1", Provider: dnsaccountdata.ProviderCloudflare, APIToken: "ok"})

	res, err := s.CheckAll(context.Background())
	if err != nil {
		t.Fatalf("全部检测失败: %v", err)
	}
	if res.Total != 1 || res.OK != 1 || res.Fail != 0 || len(res.Items) != 1 {
		t.Fatalf("汇总结果错误: %+v", res)
	}
}

// 全部检测（并发）：逐个回写并汇总连通/失败数。
func TestCheckAllConcurrent(t *testing.T) {
	newTestDB(t)
	RegisterCredentialVerifier(func(ctx context.Context, cred *Credentials) error {
		if strings.Compare(cred.APIToken, "bad") == 0 {
			return errors.New("凭据错误")
		}
		return nil
	})
	s := NewService()
	saveAccount(t, s, &Input{Name: "cf-ok", Provider: dnsaccountdata.ProviderCloudflare, APIToken: "ok"})
	saveAccount(t, s, &Input{Name: "cf-bad", Provider: dnsaccountdata.ProviderCloudflare, APIToken: "bad"})

	res, err := s.CheckAllConcurrent(context.Background())
	if err != nil {
		t.Fatalf("全部检测失败: %v", err)
	}
	if res.Total != 2 || res.OK != 1 || res.Fail != 1 || res.CheckedAt == 0 {
		t.Fatalf("汇总结果错误: %+v", res)
	}
}

func TestTruncateMessage(t *testing.T) {
	long := strings.Repeat("x", 600)
	got := truncateMessage(long)
	if len(got) != 480+3 || !strings.HasSuffix(got, `...`) {
		t.Fatalf("超长描述应被截断: len=%d", len(got))
	}
	if strings.Compare(truncateMessage("short"), "short") != 0 {
		t.Fatal("短描述不应被改动")
	}
}

// 默认策略：定时检测关闭，周期 60 分钟；越界周期回退默认值。
func TestConnCheckSettingsDefaults(t *testing.T) {
	def := defaultConnCheckSettings()
	if def.Enabled || def.IntervalMinutes != connCheckInterval {
		t.Fatalf("默认策略错误: %+v", def)
	}
	s := &ConnCheckSettings{Enabled: true, IntervalMinutes: 1}
	s.Normalize()
	if s.IntervalMinutes != connCheckInterval {
		t.Fatalf("低于下限应回退默认: %+v", s)
	}
	s.IntervalMinutes = 99999
	s.Normalize()
	if s.IntervalMinutes != connCheckMaxInterval {
		t.Fatalf("高于上限应钳制: %+v", s)
	}
}

// 未开启定时检测时，一轮调度直接跳过（不触碰数据库）。
func TestConnSchedulerRunOnceDisabled(t *testing.T) {
	setConnCheckCache(&ConnCheckSettings{Enabled: false, IntervalMinutes: 60})
	t.Cleanup(ResetConnCheckCacheForTest)
	ok, fail := NewConnScheduler(NewService()).RunOnce()
	if ok != 0 || fail != 0 {
		t.Fatalf("未启用时不应检测: ok=%d fail=%d", ok, fail)
	}
}
