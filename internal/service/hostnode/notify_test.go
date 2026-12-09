package hostnode

import (
	"strings"
	"testing"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// collectNotify 替换发布实现为内存收集，测试结束自动还原。
func collectNotify(t *testing.T) *[]*notifydata.PublishNodeInput {
	t.Helper()
	got := make([]*notifydata.PublishNodeInput, 0, 2)
	prev := publishNodeNotify
	publishNodeNotify = func(in *notifydata.PublishNodeInput) {
		got = append(got, in)
	}
	t.Cleanup(func() { publishNodeNotify = prev })
	return &got
}

// TestBuildNodeStatusAlert 状态翻转通知：首次检测只建基线，离线 / 恢复各一条。
func TestBuildNodeStatusAlert(t *testing.T) {
	node := &hostnodedata.HostNode{
		Uuid: `node-1`, Name: `node-a`, Address: `http://10.0.0.2:12395`,
		Status: hostnodedata.StatusOnline, LastCheckAt: 1700000000,
	}
	// 首次检测（从未探测过）：不下结论
	fresh := *node
	fresh.LastCheckAt = 0
	if alert := buildNodeStatusAlert(&fresh, hostnodedata.StatusOffline, `连接超时`); alert.ok {
		t.Fatalf("首次检测只应建立基线，实际 %+v", alert)
	}

	offline := buildNodeStatusAlert(node, hostnodedata.StatusOffline, `连接超时`)
	if !offline.ok || strings.Compare(offline.level, notifydata.LevelError) != 0 {
		t.Fatalf("离线应为 error 级通知，实际 %+v", offline)
	}
	if !strings.Contains(offline.title, `node-a`) || !strings.Contains(offline.content, `连接超时`) {
		t.Fatalf("离线通知应带节点名与原因，实际 %+v", offline)
	}

	recovered := buildNodeStatusAlert(node, hostnodedata.StatusOnline, ``)
	if !recovered.ok || strings.Compare(recovered.level, notifydata.LevelInfo) != 0 {
		t.Fatalf("恢复应为 info 级通知，实际 %+v", recovered)
	}
	if !strings.Contains(recovered.content, `10.0.0.2`) {
		t.Fatalf("恢复通知应带节点地址，实际 %+v", recovered)
	}

	// 未知状态（探测被跳过）不通知
	if alert := buildNodeStatusAlert(node, hostnodedata.StatusUnknown, ``); alert.ok {
		t.Fatalf("未知状态不应通知，实际 %+v", alert)
	}
	// nil 节点防御
	if alert := buildNodeStatusAlert(nil, hostnodedata.StatusOffline, ``); alert.ok {
		t.Fatalf("nil 节点不应通知，实际 %+v", alert)
	}
}

// TestNotifyNodeApplyContent 接入申请通知：warn 级、带主机名与地址、指引到审批入口。
func TestNotifyNodeApplyContent(t *testing.T) {
	got := collectNotify(t)
	notifyNodeApply(&hostnodedata.NodeApply{Hostname: `node-b`, Address: `http://10.0.0.3:12395`})
	notifyNodeApply(nil) // 防御：nil 不发
	if len(*got) != 1 {
		t.Fatalf("应只发布 1 条通知，实际 %d", len(*got))
	}
	msg := (*got)[0]
	if strings.Compare(msg.Level, notifydata.LevelWarn) != 0 {
		t.Fatalf("接入申请应为 warn 级，实际 %s", msg.Level)
	}
	if !strings.Contains(msg.Title, `node-b`) || !strings.Contains(msg.Content, `10.0.0.3`) {
		t.Fatalf("通知应带节点名与地址，实际 %+v", msg)
	}
	// 申请阶段节点还没有 UUID，标签用主机名
	if strings.Compare(msg.NodeUUID, ``) != 0 || strings.Compare(msg.NodeName, `node-b`) != 0 {
		t.Fatalf("申请通知应无 uuid 且以主机名作标签，实际 uuid=%q name=%q", msg.NodeUUID, msg.NodeName)
	}
	if !strings.Contains(msg.Content, `待审批`) {
		t.Fatalf("通知应指引到待审批入口，实际 %+v", msg)
	}
}

// TestNotifyNodeStatusCarriesNode 节点状态翻转通知应携带节点 UUID 与展示名
// （多节点部署下前端据此显示节点标签）。
func TestNotifyNodeStatusCarriesNode(t *testing.T) {
	got := collectNotify(t)
	node := &hostnodedata.HostNode{
		Uuid: `node-1`, Name: `node-a`, Address: `http://10.0.0.2:12395`,
		Status: hostnodedata.StatusOnline, LastCheckAt: 1700000000,
	}
	notifyNodeStatus(node, hostnodedata.StatusOffline, `连接超时`)
	if len(*got) != 1 {
		t.Fatalf("应发布 1 条通知，实际 %d", len(*got))
	}
	msg := (*got)[0]
	if strings.Compare(msg.NodeUUID, `node-1`) != 0 || strings.Compare(msg.NodeName, `node-a`) != 0 {
		t.Fatalf("状态通知应带节点 uuid 与展示名，实际 uuid=%q name=%q", msg.NodeUUID, msg.NodeName)
	}
}

// TestApplyPublishesOnceOnNew 同一张申请重复提交只通知一次（幂等刷新不再提醒）。
func TestApplyPublishesOnceOnNew(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-notify-test-key`)
	svc, _ := newMetricTestService(t)
	got := collectNotify(t)

	in := &hostnodedata.ApplyInput{
		RequestId: `req-notify-1`,
		Secret:    testApplySecret,
		Hostname:  `node-c`,
		Address:   `http://10.0.0.4:12395`,
	}
	if _, err := svc.Apply(in); err != nil {
		t.Fatalf("受理申请失败: %v", err)
	}
	if _, err := svc.Apply(in); err != nil {
		t.Fatalf("重复受理申请失败: %v", err)
	}
	if len(*got) != 1 {
		t.Fatalf("新申请只应通知一次，实际 %d 条", len(*got))
	}
}
