package nodeagent

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestSetJoinNormalizesMaster 主节点地址的规范化与拒收。
//
// 地址由接入命令或表单直接写入，一旦收下不可用的地址，节点会静默地永远
// 连不上主节点，因此这里逐个守住边界。
func TestSetJoinNormalizesMaster(t *testing.T) {
	svc := newTestService(t)

	invalid := []string{
		``,                     // 空
		`   `,                  // 空白
		`10.0.0.1:12395`,       // 缺协议（url.Parse 会把 10.0.0.1 当 scheme）
		`ftp://10.0.0.1:12395`, // 非 http/https
		`http://`,              // 缺主机
		`%zz`,                  // 非法 URL
		`https:///path`,        // 缺主机
	}
	for _, master := range invalid {
		if _, err := svc.SetJoin(master); !errors.Is(err, berrors.ErrInvalidInput) {
			t.Fatalf("地址 %q 应被拒绝，实际 %v", master, err)
		}
	}
	if master, err := svc.Master(); err != nil || strings.Compare(master, ``) != 0 {
		t.Fatalf("拒绝时不应写入任何接入信息，实际 %q (err=%v)", master, err)
	}

	valid := []struct{ input, want string }{
		{`http://10.0.0.1:12395`, `http://10.0.0.1:12395`},
		{`  http://10.0.0.1:12395/  `, `http://10.0.0.1:12395`}, // 去空白与尾斜杠
		{`https://panel.example.com/admin`, `https://panel.example.com/admin`},
	}
	for _, item := range valid {
		got, err := svc.SetJoin(item.input)
		if err != nil {
			t.Fatalf("地址 %q 应被接受，实际 %v", item.input, err)
		}
		if strings.Compare(got, item.want) != 0 {
			t.Fatalf("地址 %q 规范化应为 %q，实际 %q", item.input, item.want, got)
		}
		master, err := svc.Master()
		if err != nil || strings.Compare(master, item.want) != 0 {
			t.Fatalf("地址 %q 应落库为 %q，实际 %q (err=%v)", item.input, item.want, master, err)
		}
	}
}

// TestJoined 接入状态判定（「最多两级节点」约束的输入）：
// 未配置 → false；只填主节点地址（申请中）仍为 false；领到 API Key → true；解除 → false。
func TestJoined(t *testing.T) {
	svc := newTestService(t)
	if svc.Joined() {
		t.Fatal(`未配置接入时不应判定为子节点`)
	}
	if _, err := svc.SetJoin(testMaster); err != nil {
		t.Fatalf("保存主节点地址失败: %v", err)
	}
	if svc.Joined() {
		t.Fatal(`仅提交申请、尚未被纳管时不应判定为子节点`)
	}
	const nodeUuid = `node-uuid-joined`
	if err := svc.saveAPIKey(nodeUuid, newTestAPIKey(nodeUuid, `abcdef0123456789`)); err != nil {
		t.Fatalf("保存 API Key 失败: %v", err)
	}
	if !svc.Joined() {
		t.Fatal(`领到 API Key 后应判定为子节点`)
	}
	if err := svc.Leave(); err != nil {
		t.Fatalf("解除接入失败: %v", err)
	}
	if svc.Joined() {
		t.Fatal(`解除接入后不应再判定为子节点`)
	}
}

// TestLeaveClearsMaster 解除接入须同时清掉主节点地址（否则面板会显示
// 「已接入 X」却无法工作）。
func TestLeaveClearsMaster(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.SetJoin(testMaster); err != nil {
		t.Fatalf("保存地址失败: %v", err)
	}
	if master, err := svc.Master(); err != nil || strings.Compare(master, testMaster) != 0 {
		t.Fatalf("接入后应记住主节点地址，实际 %q (err=%v)", master, err)
	}
	if err := svc.Leave(); err != nil {
		t.Fatalf("解除接入失败: %v", err)
	}
	if master, err := svc.Master(); err != nil || strings.Compare(master, ``) != 0 {
		t.Fatalf("解除接入后地址应清空，实际 %q (err=%v)", master, err)
	}
	// 幂等：重复解除不报错
	if err := svc.Leave(); err != nil {
		t.Fatalf("重复解除接入应幂等，实际 %v", err)
	}
}
