package hostnode

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// upgradeAgent 模拟节点的 /api/agent/upgrade：GET 回状态、POST 回「已受理」。
type upgradeAgent struct {
	mu         sync.Mutex
	token      string
	posts      int
	latest     string
	upgradable bool
}

func (a *upgradeAgent) setToken(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token = token
}

func (a *upgradeAgent) postCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.posts
}

func (a *upgradeAgent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	token, latest, upgradable := a.token, a.latest, a.upgradable
	if r.Method == http.MethodPost {
		a.posts++
	}
	a.mu.Unlock()

	if token == `` || r.Header.Get("X-Node-Token") != token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	view := map[string]any{
		"current_version": "1.0.0",
		"latest_version":  latest,
		"has_update":      upgradable,
		"ignored":         false,
		"upgradable":      upgradable,
		"method":          "binary",
		"message":         "",
		"channel":         "stable",
		"restartable":     true,
		"pending":         false,
		"running":         r.Method == http.MethodPost,
		"checked_at":      1700000000,
	}
	body, _ := json.Marshal(map[string]any{"code": 200, "data": view})
	_, _ = w.Write(body)
}

// TestUpgradeSnapshotAndCache 检查升级状态：透传节点自报结果并回写缓存列。
func TestUpgradeSnapshotAndCache(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-upgrade-test-key`)
	svc, repo := newMetricTestService(t)

	agent := &upgradeAgent{latest: `1.1.0`, upgradable: true}
	agentSrv := httptest.NewServer(agent)
	t.Cleanup(agentSrv.Close)

	created, err := svc.Create(&hostnodedata.CreateInput{Name: "n1", Address: agentSrv.URL})
	if err != nil {
		t.Fatalf("建节点失败: %v", err)
	}
	agent.setToken(created.Token)

	view, err := svc.CheckUpgrade(created.Uuid)
	if err != nil {
		t.Fatalf("检查升级失败: %v", err)
	}
	if !view.Upgradable || view.LatestVersion != `1.1.0` || view.CurrentVersion != `1.0.0` {
		t.Fatalf("升级状态解析错误: %+v", view)
	}

	// 缓存列已回写：列表页据此展示「可升级 → 版本」，无需每次点开
	row, err := repo.GetBy(&hostnodedata.QueryRequest{Uuid: &created.Uuid})
	if err != nil {
		t.Fatalf("读节点失败: %v", err)
	}
	if row.LatestVersion != `1.1.0` || !row.Upgradable || row.UpgradeCheckAt == 0 {
		t.Fatalf("升级状态未回写缓存: %+v", row)
	}
}

// TestStartUpgradeAndBatch 单节点与批量下发：成功计数、失败明细、空目标语义。
func TestStartUpgradeAndBatch(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-upgrade-test-key`)
	svc, _ := newMetricTestService(t)

	agent := &upgradeAgent{latest: `1.1.0`, upgradable: true}
	agentSrv := httptest.NewServer(agent)
	t.Cleanup(agentSrv.Close)

	created, err := svc.Create(&hostnodedata.CreateInput{Name: "n1", Address: agentSrv.URL})
	if err != nil {
		t.Fatalf("建节点失败: %v", err)
	}
	agent.setToken(created.Token)
	// 必须先探到在线：批量下发会跳过离线节点
	if status, err := svc.Check(created.Uuid); err != nil || status != hostnodedata.StatusOnline {
		t.Fatalf("节点应在线，实际 %q (err=%v)", status, err)
	}

	// 单节点下发
	view, err := svc.StartUpgrade(created.Uuid, true)
	if err != nil {
		t.Fatalf("下发升级失败: %v", err)
	}
	if !view.Running || agent.postCount() != 1 {
		t.Fatalf("节点应收到一次升级指令: running=%v posts=%d", view.Running, agent.postCount())
	}

	// 批量下发：显式指定 uuid
	result, err := svc.StartUpgradeBatch(&hostnodedata.UpgradeInput{Uuids: []string{created.Uuid}, Restart: true})
	if err != nil {
		t.Fatalf("批量升级失败: %v", err)
	}
	if result.Total != 1 || result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("批量结果错误: %+v", result)
	}

	// 不存在的节点：如实报失败，不静默跳过
	result, err = svc.StartUpgradeBatch(&hostnodedata.UpgradeInput{Uuids: []string{`no-such-uuid`}})
	if err != nil {
		t.Fatalf("批量升级不应整体失败: %v", err)
	}
	if result.Failed != 1 || !strings.Contains(result.Items[0].Message, `节点不存在`) {
		t.Fatalf("不存在的节点应报「节点不存在」: %+v", result.Items)
	}

	// 空目标（既没指定 uuid，也没有可升级节点）：前提未满足，不能算「成功处理 0 台」
	agent.mu.Lock()
	agent.upgradable = false
	agent.mu.Unlock()
	// 用 CheckUpgrade 而不是 Check：只有前者会刷新 upgradable 缓存列
	if _, err := svc.CheckUpgrade(created.Uuid); err != nil {
		t.Fatalf("刷新升级状态失败: %v", err)
	}
	if _, err := svc.StartUpgradeBatch(&hostnodedata.UpgradeInput{}); !errors.Is(err, berrors.ErrInvalidInput) {
		t.Fatalf("无可升级节点时应报 ErrInvalidInput，实际 %v", err)
	}
}

// TestUpgradeBatchConcurrency 批量执行器的并发汇总：失败被逐条记录且不拖垮其它节点。
func TestUpgradeBatchConcurrency(t *testing.T) {
	nodes := []*hostnodedata.HostNode{
		{Uuid: `a`, Name: `a`},
		{Uuid: `b`, Name: `b`},
		{Uuid: `c`, Name: `c`},
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	result := runUpgradeBatch(`测试`, nodes, func(node *hostnodedata.HostNode) error {
		mu.Lock()
		seen[node.Uuid] = true
		mu.Unlock()
		if node.Uuid == `b` {
			return errors.New(`节点不可达`)
		}
		return nil
	})
	if result.Total != 3 || result.Succeeded != 2 || result.Failed != 1 {
		t.Fatalf("汇总错误: %+v", result)
	}
	if len(seen) != 3 {
		t.Fatalf("应逐节点执行，实际 %v", seen)
	}
	for _, item := range result.Items {
		if item.Uuid == `b` && (item.Success || item.Message != `节点不可达`) {
			t.Fatalf("失败明细错误: %+v", item)
		}
	}

	// 空列表：不算失败，也不应 panic
	empty := runUpgradeBatch(`测试`, nil, func(*hostnodedata.HostNode) error {
		t.Fatal("空列表不应触发任何调用")
		return nil
	})
	if empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("空列表结果应为空: %+v", empty)
	}
}
