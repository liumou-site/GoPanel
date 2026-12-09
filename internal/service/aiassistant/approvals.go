package aiassistant

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// 命令审批凭证：进程内短 TTL、一次性、绑定用户与命令原文。
// 即使有人绕过界面直接调用执行端点，也拿不到合法凭证，命令绝不自动执行。
const (
	approvalTTL        = 5 * time.Minute
	maxSuggestions     = 8
	maxCommandLen      = 2000
	ErrApprovalInvalid = `审批凭证无效或已过期，请重新发起一次对话`
)

// approval 一条待审批命令的凭证。
type approval struct {
	id        string
	userID    string
	cmd       string
	cwd       string
	expiresAt time.Time
}

type approvalStore struct {
	mu    sync.Mutex
	items map[string]*approval
}

var approvalState = &approvalStore{items: make(map[string]*approval)}

// rawCommand AI 在围栏中给出的命令声明（仅供内部解析）。
type rawCommand struct {
	Cmd    string `json:"cmd"`
	Cwd    string `json:"cwd"`
	Reason string `json:"reason"`
	Risk   string `json:"risk"`
}

// signApprovals 在流式回答结束后为每条建议命令签发凭证。
func signApprovals(userID string, raws []rawCommand) []aidata.CommandSuggestion {
	out := make([]aidata.CommandSuggestion, 0, len(raws))
	approvalState.mu.Lock()
	defer approvalState.mu.Unlock()
	pruneExpired()
	for _, raw := range raws {
		id, err := newApprovalID()
		if err != nil {
			continue
		}
		approvalState.items[id] = &approval{
			id: id, userID: userID, cmd: raw.Cmd, cwd: raw.Cwd,
			expiresAt: time.Now().Add(approvalTTL),
		}
		out = append(out, aidata.CommandSuggestion{
			ApprovalID: id, Cmd: raw.Cmd, Cwd: raw.Cwd,
			Reason: raw.Reason, Risk: normalizeRisk(raw.Risk),
		})
	}
	return out
}

// consumeApproval 校验并消费凭证（一次性）；任何不一致都拒绝执行。
func consumeApproval(userID, id, cmd, cwd string) error {
	if strings.Compare(id, ``) == 0 {
		return errors.New(ErrApprovalInvalid)
	}
	approvalState.mu.Lock()
	defer approvalState.mu.Unlock()
	pruneExpired()
	item, ok := approvalState.items[id]
	if !ok {
		return errors.New(ErrApprovalInvalid)
	}
	delete(approvalState.items, id)
	if strings.Compare(item.userID, userID) != 0 || strings.Compare(item.cmd, cmd) != 0 || strings.Compare(item.cwd, cwd) != 0 ||
		time.Now().After(item.expiresAt) {
		return errors.New(`审批凭证与命令内容不匹配，已拒绝执行`)
	}
	return nil
}

// pruneExpired 清理过期凭证（调用方必须持有 approvalState.mu）。
func pruneExpired() {
	now := time.Now()
	for id, item := range approvalState.items {
		if now.After(item.expiresAt) {
			delete(approvalState.items, id)
		}
	}
}

func newApprovalID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ``, fmt.Errorf(`生成审批凭证失败：%w`, err)
	}
	return hex.EncodeToString(buf), nil
}

func normalizeRisk(risk string) string {
	switch risk {
	case `high`, `medium`, `low`:
		return risk
	default:
		return `medium`
	}
}
