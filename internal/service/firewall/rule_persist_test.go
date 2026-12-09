package firewall

import (
	"errors"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// boolPtr 便于构造「显式传 true / false」与「未传」两种入参
func boolPtr(v bool) *bool { return &v }

// TestCreateRuleOptionPersist 持久化默认值：未传 = 持久化，显式 false 才是仅本次运行
func TestCreateRuleOptionPersist(t *testing.T) {
	cases := []struct {
		name string
		opt  *CreateRuleOption
		want bool
	}{
		{"未传 permanent 默认持久化", &CreateRuleOption{}, true},
		{"显式 true 持久化", &CreateRuleOption{Permanent: boolPtr(true)}, true},
		{"显式 false 仅本次运行", &CreateRuleOption{Permanent: boolPtr(false)}, false},
	}
	for _, c := range cases {
		if got := c.opt.Persist(); got != c.want {
			t.Errorf("%s：Persist() = %v，期望 %v", c.name, got, c.want)
		}
	}
	// 空指针调用也要按默认（持久化）处理，避免 service 层出现 nil 解引用
	var nilOpt *CreateRuleOption
	if !nilOpt.Persist() {
		t.Error("nil 选项应按默认持久化处理")
	}
}

// TestIptablesAddPersistsByDefault 默认持久化：下发规则后要写持久化配置
func TestIptablesAddPersistsByDefault(t *testing.T) {
	calls := stubExec(t, nil)

	if err := newIptables(NewRunner()).Add(&CreateRuleOption{
		Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `8080`,
	}); err != nil {
		t.Fatalf("新增规则不应报错：%v", err)
	}
	got := commandLines(calls)
	if len(got) == 0 || strings.Compare(got[0], `iptables -A INPUT -p tcp --dport 8080 -j ACCEPT`) != 0 {
		t.Fatalf("第一条命令应为规则下发，实际 %v", got)
	}
	if len(got) != 2 || strings.Compare(got[1], `netfilter-persistent save`) != 0 {
		t.Fatalf("默认持久化应随后保存规则，实际 %v", got)
	}
}

// TestIptablesAddRuntimeOnly 显式关闭持久化时不得写持久化配置
func TestIptablesAddRuntimeOnly(t *testing.T) {
	calls := stubExec(t, nil)

	if err := newIptables(NewRunner()).Add(&CreateRuleOption{
		Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `8080`,
		Permanent: boolPtr(false),
	}); err != nil {
		t.Fatalf("新增规则不应报错：%v", err)
	}
	if got := commandLines(calls); len(got) != 1 {
		t.Fatalf("仅本次运行只应下发一条命令，实际 %v", got)
	}
}

// TestIptablesAddPersistFallback 无 netfilter-persistent 时走兜底落盘
func TestIptablesAddPersistFallback(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`netfilter-persistent save`: execFailure("netfilter-persistent: command not found"),
		`service iptables save`:     execFailure("iptables: unrecognized service"),
	})

	if err := newIptables(NewRunner()).Add(&CreateRuleOption{
		Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`,
	}); err != nil {
		t.Fatalf("兜底落盘成功时不应报错：%v", err)
	}
}

// TestIptablesAddPersistFailure 持久化彻底失败时必须报错，且错误信息说明规则已生效
func TestIptablesAddPersistFailure(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`netfilter-persistent save`: execFailure("netfilter-persistent: command not found"),
		`service iptables save`:     execFailure("iptables: unrecognized service"),
		`sh -c mkdir -p /etc/iptables && iptables-save > /etc/iptables/rules.v4`: execFailure("sh: 1: iptables-save: not found"),
	})

	err := newIptables(NewRunner()).Add(&CreateRuleOption{
		Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `80`,
	})
	if !errors.Is(err, ErrPersistFailed) {
		t.Fatalf("应返回 ErrPersistFailed，实际 %v", err)
	}
	if !strings.Contains(err.Error(), `规则已生效`) {
		t.Fatalf("错误信息应说明规则已生效，避免用户以为要重新添加，实际 %q", err.Error())
	}
}

// TestIptablesRemoveSyncsPersistedRules 删除后要同步持久化配置，否则规则重启后回来
func TestIptablesRemoveSyncsPersistedRules(t *testing.T) {
	calls := stubExec(t, nil)

	rule := &firewalldata.Rule{ID: `filter|INPUT|3`}
	if err := newIptables(NewRunner()).Remove(rule); err != nil {
		t.Fatalf("删除规则不应报错：%v", err)
	}
	got := commandLines(calls)
	if len(got) != 2 || strings.Compare(got[0], `iptables -t filter -D INPUT 3`) != 0 || strings.Compare(got[1], `netfilter-persistent save`) != 0 {
		t.Fatalf("删除后应同步持久化配置，实际 %v", got)
	}
}

// TestDockerRuleDetection Docker 自动规则识别的各条口径
func TestDockerRuleDetection(t *testing.T) {
	cases := []struct {
		name string
		rule *firewalldata.Rule
		want bool
	}{
		{"DOCKER 链", &firewalldata.Rule{Zone: `filter/DOCKER`}, true},
		{"跳转目标为 Docker 链", &firewalldata.Rule{Target: `DOCKER`}, true},
		{"docker0 网桥", &firewalldata.Rule{Raw: `-A FORWARD -o docker0 -j ACCEPT`}, true},
		{"docker_gwbridge 网桥", &firewalldata.Rule{Raw: `-A FORWARD -o docker_gwbridge -j ACCEPT`}, true},
		{"Docker 默认网段", &firewalldata.Rule{Raw: `-A POSTROUTING -s 172.17.0.0/16 -j MASQUERADE`}, true},
		{"自定义网桥网段（172.16~31）", &firewalldata.Rule{Raw: `-A POSTROUTING -s 172.20.0.0/16 -j MASQUERADE`}, true},
		{"用户自己的放行规则", &firewalldata.Rule{Zone: `filter/INPUT`, Target: `ACCEPT`, Raw: `-A INPUT -p tcp --dport 22 -j ACCEPT`}, false},
		{"172 段之外不误判", &firewalldata.Rule{Raw: `-A POSTROUTING -s 172.32.0.0/16 -j MASQUERADE`}, false},
		{"空规则", &firewalldata.Rule{}, false},
		{"nil 规则", nil, false},
	}
	for _, c := range cases {
		if got := isDockerRule(c.rule); got != c.want {
			t.Errorf("%s：isDockerRule = %v，期望 %v", c.name, got, c.want)
		}
	}
}

// TestExcludeDockerRules 剔除统计：返回保留规则数与剔除条数
func TestExcludeDockerRules(t *testing.T) {
	rules := []*firewalldata.Rule{
		{Zone: `filter/INPUT`, Raw: `-A INPUT -p tcp --dport 22 -j ACCEPT`},
		{Zone: `filter/DOCKER`, Raw: `-A DOCKER -j ACCEPT`},
		{Zone: `nat/POSTROUTING`, Raw: `-A POSTROUTING -s 172.17.0.0/16 -j MASQUERADE`},
	}
	kept, skipped := excludeDockerRules(rules)
	if len(kept) != 1 || skipped != 2 {
		t.Fatalf("应保留 1 条、剔除 2 条，实际保留 %d 条、剔除 %d 条", len(kept), skipped)
	}
	if strings.Compare(kept[0].Zone, `filter/INPUT`) != 0 {
		t.Fatalf("保留的应是用户规则，实际 %+v", kept[0])
	}
}
