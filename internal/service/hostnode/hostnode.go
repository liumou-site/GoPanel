// Package hostnode 主机节点业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/hostnode_service.go：
// 覆盖节点 CRUD、agent 在线探测（/agent/status）、配置推送（/agent/config）。
//
// 凭据约定（ISSUE #213）：
//   - 入参走 CreateInput / UpdateInput，出参走 hostnodedata.View（不含 Token）；
//   - 令牌落库前经 internal/secret 加密（ContextHostNodeToken），库中无明文。
package hostnode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/hostnode"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// agentTimeout 单次探测/推送超时。
const agentTimeout = 10 * time.Second

// Service 主机节点服务。
type Service struct {
	repo *hostnode.Repo // 主机节点仓储
}

// New 创建主机节点服务。
func New() *Service {
	return &Service{repo: hostnode.New()}
}

// List 分页查询节点（出参为不含令牌的视图）。
func (s *Service) List(query *hostnodedata.QueryRequest) ([]*hostnodedata.View, int64, error) {
	rows, total, err := s.repo.List(query)
	if err != nil {
		return nil, 0, err
	}
	return hostnodedata.NewViews(rows), total, nil
}

// Get 查询单个节点视图（不含令牌）。
func (s *Service) Get(uuid string) (*hostnodedata.View, error) {
	m, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	return hostnodedata.NewView(m), nil
}

// loadEntity 取实体（含令牌密文，仅内部使用：探测/推送/编辑回填）。
func (s *Service) loadEntity(uuid string) (*hostnodedata.HostNode, error) {
	return s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
}

// Create 新增节点（名称唯一性校验；令牌加密落库）。
func (s *Service) Create(in *hostnodedata.CreateInput) (string, error) {
	if in.Name == `` || in.Address == `` || in.Token == `` {
		return ``, berrors.ErrInvalidInput
	}
	exists, err := s.repo.Count(&hostnodedata.QueryRequest{Name: &in.Name})
	if err != nil {
		return ``, err
	}
	if exists > 0 {
		return ``, berrors.ErrConflict
	}
	token, err := EncryptToken(in.Token)
	if err != nil {
		return ``, err
	}
	m := &hostnodedata.HostNode{Name: in.Name, Address: in.Address, Token: token, Remark: in.Remark}
	m.ApplyDefaults()
	if err := s.repo.Create(m); err != nil {
		return ``, err
	}
	return m.Uuid, nil
}

// Update 编辑节点（令牌留空表示保持不变；非空则重新加密）。
func (s *Service) Update(uuid string, in *hostnodedata.UpdateInput) error {
	old, err := s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
	if err != nil {
		return err
	}
	token := old.Token
	if in.Token != `` {
		if token, err = EncryptToken(in.Token); err != nil {
			return err
		}
	}
	m := &hostnodedata.HostNode{Id: old.Id, Uuid: uuid, Name: in.Name, Address: in.Address, Token: token, Remark: in.Remark}
	m.ApplyDefaults()
	return s.repo.Update(m)
}

// Delete 删除节点。
func (s *Service) Delete(uuid string) error {
	return s.repo.Delete(&hostnodedata.QueryRequest{Uuid: &uuid})
}

// agentStatusResponse 节点 /agent/status 响应体。
type agentStatusResponse struct {
	Version string `json:"version"` // agent 版本号
	OS      string `json:"os"`      // 节点操作系统
	Arch    string `json:"arch"`    // 节点系统架构
}

// Check 按 uuid 探测节点状态（在线监控；令牌在服务内解密）。
func (s *Service) Check(uuid string) error {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return err
	}
	return s.checkEntity(node)
}

// CheckEntity 探测指定实体（服务内部/周期任务使用，入参已含令牌密文）。
func (s *Service) CheckEntity(node *hostnodedata.HostNode) error { return s.checkEntity(node) }

// checkEntity 探测节点状态：调用节点 /agent/status 并回写数据库。
func (s *Service) checkEntity(node *hostnodedata.HostNode) error {
	token, err := DecryptToken(node.Token)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: agentTimeout}
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(node.Address, `/`)+`/agent/status`, nil)
	if err != nil {
		return err
	}
	req.Header.Set(`X-Node-Token`, token)
	resp, err := client.Do(req)
	if err != nil {
		return s.markStatus(node, hostnodedata.StatusUpdate{Status: `offline`})
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return s.markStatus(node, hostnodedata.StatusUpdate{Status: `offline`})
	}
	var envelope struct {
		Code int                 `json:"code"` // 响应业务码
		Data agentStatusResponse `json:"data"` // 状态数据
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	st := envelope.Data
	return s.markStatus(node, hostnodedata.StatusUpdate{
		Status: `online`, Version: st.Version, OS: st.OS, Arch: st.Arch,
	})
}

// CheckAll 探测全部节点状态（监控周期任务调用；数据库未就绪时跳过）。
func (s *Service) CheckAll() {
	if s.repo.Ready() != nil {
		return
	}
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		return
	}
	for _, node := range nodes {
		_ = s.checkEntity(node)
	}
}

// markStatus 回写节点状态与最近探测时间。
func (s *Service) markStatus(node *hostnodedata.HostNode, update hostnodedata.StatusUpdate) error {
	update.Uuid = node.Uuid
	update.LastCheckAt = util.ToUint(time.Now().Unix())
	return s.repo.UpdateStatus(&update)
}

// AgentConfigPush 推送到节点 /agent/config 的请求体。
type AgentConfigPush struct {
	Type    string `json:"type"`    // 配置类型：caddyfile / nginx
	Name    string `json:"name"`    // 配置文件名
	Content string `json:"content"` // 配置内容
}

// PushConfig 按 uuid 向节点推送配置文件（令牌在服务内解密）。
func (s *Service) PushConfig(uuid string, push AgentConfigPush) error {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return err
	}
	token, err := DecryptToken(node.Token)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: agentTimeout}
	payload, err := json.Marshal(push)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(node.Address, `/`)+`/agent/config`, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set(`X-Node-Token`, token)
	req.Header.Set(`Content-Type`, `application/json`)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`节点返回 HTTP %d`, resp.StatusCode)
	}
	return nil
}

var monitorOnce sync.Once

// StartMonitor 启动节点状态监控周期任务（60 秒一轮，单例）。
func (s *Service) StartMonitor() {
	monitorOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(60 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				s.CheckAll()
			}
		}()
	})
}
