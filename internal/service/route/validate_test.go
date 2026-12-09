// validate_test.go 路由 / 策略路由入参校验的纯函数测试。
package route

import (
	"errors"
	"strings"
	"testing"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
)

func TestValidateCreate(t *testing.T) {
	cases := []struct {
		name string
		req  routedata.CreateRequest
		ok   bool
	}{
		{`完整 IPv4 静态路由`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Device: `eth0`}, true},
		{`仅网关（内核推算网卡）`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`}, true},
		{`仅网卡（直连网段）`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Device: `eth0`}, true},
		{`主机地址`, routedata.CreateRequest{Destination: `10.0.0.1`, Gateway: `192.168.1.1`}, true},
		{`默认路由`, routedata.CreateRequest{Destination: `default`, Gateway: `192.168.1.1`}, true},
		{`自定义表号`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Table: `100`}, true},
		{`空目标`, routedata.CreateRequest{Gateway: `192.168.1.1`}, false},
		{`目标非法`, routedata.CreateRequest{Destination: `10.0.0.0/33`, Gateway: `192.168.1.1`}, false},
		{`网关非法`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `1.1.1.256`}, false},
		{`网关与网卡都缺`, routedata.CreateRequest{Destination: `10.0.0.0/8`}, false},
		{`默认路由缺网关`, routedata.CreateRequest{Destination: `default`, Device: `eth0`}, false},
		{`local 表禁写`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Table: `local`}, false},
		{`表号越界`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Table: `300`}, false},
		{`地址族不匹配`, routedata.CreateRequest{Family: `ipv6`, Destination: `2001:db8::/32`, Gateway: `192.168.1.1`}, false},
		{`网卡名非法`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Device: `eth/0`}, false},
		{`度量值为负`, routedata.CreateRequest{Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Metric: -1}, false},
	}
	for _, tc := range cases {
		req := tc.req
		err := validateCreate(&req)
		if tc.ok && err != nil {
			t.Errorf("%s：不应报错，实际 %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s：应被拒绝", tc.name)
		}
		if !tc.ok && err != nil && !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s：应返回 ErrInvalidInput，实际 %v", tc.name, err)
		}
	}
}

func TestValidateCreateNormalizes(t *testing.T) {
	req := routedata.CreateRequest{Family: `  `, Destination: ` 10.0.0.0/8 `, Gateway: ` 192.168.1.1 `, Device: ` eth0 `}
	if err := validateCreate(&req); err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if strings.Compare(req.Family, `ipv4`) != 0 || strings.Compare(req.Table, routedata.TableMain) != 0 {
		t.Errorf("地址族/表应归一化: %+v", req)
	}
	if strings.Compare(req.Destination, `10.0.0.0/8`) != 0 || strings.Compare(req.Gateway, `192.168.1.1`) != 0 || strings.Compare(req.Device, `eth0`) != 0 {
		t.Errorf("字段应去空白: %+v", req)
	}
}

func TestValidatePolicyCreate(t *testing.T) {
	cases := []struct {
		name string
		req  routedata.PolicyCreateRequest
		ok   bool
	}{
		{`源地址选路`, routedata.PolicyCreateRequest{From: `192.168.2.0/24`, Table: `custom`}, true},
		{`目标地址选路`, routedata.PolicyCreateRequest{To: `10.0.0.0/8`, Table: `main`}, true},
		{`标记选路`, routedata.PolicyCreateRequest{FwMark: `0x1`, Table: `100`}, true},
		{`自动优先级`, routedata.PolicyCreateRequest{From: `192.168.2.0/24`}, true},
		{`优先级越界`, routedata.PolicyCreateRequest{Priority: 40000, From: `192.168.2.0/24`}, false},
		{`优先级 32766 内核占用`, routedata.PolicyCreateRequest{Priority: 32766, From: `192.168.2.0/24`}, false},
		{`条件全空`, routedata.PolicyCreateRequest{}, false},
		{`源地址非法`, routedata.PolicyCreateRequest{From: `192.168.2.0/33`}, false},
		{`表名非法`, routedata.PolicyCreateRequest{From: `192.168.2.0/24`, Table: `bad table`}, false},
	}
	for _, tc := range cases {
		req := tc.req
		err := validatePolicyCreate(&req)
		if tc.ok && err != nil {
			t.Errorf("%s：不应报错，实际 %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s：应被拒绝", tc.name)
		}
	}
}

func TestValidateDeleteRequiresDestination(t *testing.T) {
	req := routedata.DeleteRequest{Gateway: `192.168.1.1`}
	if err := validateDelete(&req); err == nil {
		t.Error("删除路由缺少目标网段应被拒绝")
	}
}

func TestResolvePermission(t *testing.T) {
	cases := []struct {
		name            string
		euid            int
		capNet          bool
		readable        bool
		canRead, canWri bool
	}{
		{`root 可读写`, 0, false, true, true, true},
		{`持有 CAP_NET_ADMIN 可读写`, 1000, true, true, true, true},
		{`普通用户但能读`, 1000, false, true, true, false},
		{`普通用户且读不到`, 1000, false, false, false, false},
	}
	for _, tc := range cases {
		perm := resolvePermission(tc.euid, tc.capNet, tc.readable)
		if perm.CanRead != tc.canRead || perm.CanWrite != tc.canWri {
			t.Errorf("%s：can_read=%v can_write=%v，期望 %v/%v",
				tc.name, perm.CanRead, perm.CanWrite, tc.canRead, tc.canWri)
		}
		if strings.Compare(perm.Reason, ``) == 0 || strings.Compare(perm.Hint, ``) == 0 {
			t.Errorf("%s：应给出结论与补齐方式", tc.name)
		}
	}
}

func TestCapBitSet(t *testing.T) {
	// 0x1000 = bit 12 置位（CAP_NET_ADMIN）
	if !capBitSet(`0x1000`, capNetAdmin) {
		t.Error("0x1000 应判定持有 CAP_NET_ADMIN")
	}
	if capBitSet(`0x800`, capNetAdmin) {
		t.Error("0x800（bit 11）不应判定持有 CAP_NET_ADMIN")
	}
	if capBitSet(`zzz`, capNetAdmin) {
		t.Error("非法掩码应判定为无权限")
	}
}

func TestPersistEntryShape(t *testing.T) {
	req := routedata.CreateRequest{Family: `ipv4`, Destination: `10.0.0.0/8`, Gateway: `192.168.1.1`, Device: `eth0`, Metric: 50}
	validateCreate(&req)
	entry := routeEntry(&req)
	for _, want := range []string{`Destination=10.0.0.0/8`, `Gateway=192.168.1.1`, `Metric=50`} {
		if !strings.Contains(entry, want) {
			t.Errorf("持久化行应包含 %q，实际 %q", want, entry)
		}
	}
	pReq := routedata.PolicyCreateRequest{Priority: 100, From: `192.168.2.0/24`, Table: `custom`}
	validatePolicyCreate(&pReq)
	pEntry := policyEntry(&pReq)
	for _, want := range []string{`Rule=100`, `from 192.168.2.0/24`, `lookup custom`} {
		if !strings.Contains(pEntry, want) {
			t.Errorf("策略持久化行应包含 %q，实际 %q", want, pEntry)
		}
	}
}

func TestRemoveLine(t *testing.T) {
	lines := []string{`# header`, `Destination=10.0.0.0/8 Gateway=192.168.1.1`, `Destination=192.168.2.0/24 Gateway=192.168.1.1`}
	next, removed := removeLine(lines, `Destination=10.0.0.0/8 Gateway=192.168.1.1`)
	if !removed || len(next) != 2 {
		t.Fatalf("应移除命中行: removed=%v len=%d", removed, len(next))
	}
	if _, removed = removeLine(lines, `Destination=172.16.0.0/12`); removed {
		t.Error("未命中时不应报移除")
	}
}

func TestInsertBeforePolicySection(t *testing.T) {
	lines := []string{`# header`, `# --- policy rules ---`, `Rule=100 lookup custom`}
	next := insertBeforePolicySection(lines, `Destination=10.0.0.0/8 Gateway=192.168.1.1`)
	if strings.Compare(next[1], `Destination=10.0.0.0/8 Gateway=192.168.1.1`) != 0 {
		t.Errorf("静态路由应插在策略段之前: %v", next)
	}
	if strings.Compare(next[2], `# --- policy rules ---`) != 0 {
		t.Errorf("策略段标记应保留: %v", next)
	}
}
