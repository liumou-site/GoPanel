package aiasset

import (
	"strings"
	"sync"

	"cnb.cool/liumou178/GoPanel/internal/util"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
)

const refreshConcurrency = 4

// RefreshOne 刷新单个账户的连接状态与/或余额。
func (s *Service) RefreshOne(uuid string, kind aiassetdata.RefreshKind) (*aiassetdata.AccountStatusView, error) {
	if _, err := s.repo.GetAccount(uuid); err != nil {
		return nil, ErrNotFound
	}
	if err := s.refreshEntity(uuid, kind); err != nil {
		return nil, err
	}
	st, err := s.repo.GetStatus(uuid)
	if err != nil {
		return nil, err
	}
	return s.statusView(st), nil
}

// RefreshAll 批量刷新全部启用账户；失败隔离，单个账户异常不影响其他账户。
func (s *Service) RefreshAll(kind aiassetdata.RefreshKind) (*aiassetdata.RefreshSummary, error) {
	uuids, err := s.repo.AllAccountUuids()
	if err != nil {
		return nil, err
	}
	summary := &aiassetdata.RefreshSummary{Total: len(uuids)}
	sem := make(chan struct{}, refreshConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, uuid := range uuids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			refreshErr := s.refreshEntity(id, kind)
			mu.Lock()
			if refreshErr != nil {
				summary.Failed++
			} else {
				summary.Success++
			}
			mu.Unlock()
		}(uuid)
	}
	wg.Wait()
	return summary, nil
}

func (s *Service) refreshEntity(uuid string, kind aiassetdata.RefreshKind) error {
	resolved, err := s.Resolve(uuid)
	if err != nil {
		return err
	}
	st, err := s.statusEntity(uuid)
	if err != nil {
		return err
	}
	if strings.Compare(string(kind), string(aiassetdata.RefreshQuota)) != 0 {
		applyHealth(st, s.checkHealth(resolved))
	}
	if strings.Compare(string(kind), string(aiassetdata.RefreshHealth)) != 0 {
		applyQuota(st, s.queryQuota(resolved))
	}
	return s.repo.SaveStatus(st)
}

func (s *Service) statusEntity(uuid string) (*aiassetdata.AccountStatus, error) {
	st, err := s.repo.GetStatus(uuid)
	if err == nil {
		return st, nil
	}
	if !isNotFound(err) {
		return nil, err
	}
	return &aiassetdata.AccountStatus{AccountUuid: uuid, HealthStatus: aiassetdata.HealthUnknown}, nil
}

// saveHealth 保存一次连接检测结果（账户验证入口复用）。
func (s *Service) saveHealth(uuid string, result healthResult) (*aiassetdata.AccountStatus, error) {
	st, err := s.statusEntity(uuid)
	if err != nil {
		return nil, err
	}
	applyHealth(st, result)
	if err = s.repo.SaveStatus(st); err != nil {
		return nil, err
	}
	return st, nil
}

func applyHealth(st *aiassetdata.AccountStatus, h healthResult) {
	st.HealthStatus, st.KeyValid = h.Status, h.KeyValid
	st.ResponseMs, st.HTTPStatus, st.Message = h.ResponseMs, h.HTTPStatus, h.Message
	st.CheckedAt = util.ToUint(nowSeconds())
	if strings.Compare(h.Status, aiassetdata.HealthFailed) == 0 {
		st.ConsecutiveFails++
	} else {
		st.ConsecutiveFails = 0
	}
}

func applyQuota(st *aiassetdata.AccountStatus, q quotaResult) {
	st.HasQuota, st.QuotaMessage = q.HasQuota, q.Message
	st.QuotaCheckedAt = util.ToUint(nowSeconds())
	if !q.HasQuota {
		return
	}
	st.TotalGranted, st.TotalUsed, st.TotalAvailable = q.TotalGranted, q.TotalUsed, q.TotalAvailable
	st.Currency, st.AccountType = q.Currency, q.AccountType
}

func (s *Service) statusView(st *aiassetdata.AccountStatus) *aiassetdata.AccountStatusView {
	if st == nil {
		return nil
	}
	return &aiassetdata.AccountStatusView{
		HealthStatus: st.HealthStatus, KeyValid: st.KeyValid, ResponseMs: st.ResponseMs,
		HTTPStatus: st.HTTPStatus, Message: st.Message, CheckedAt: st.CheckedAt,
		ConsecutiveFails: st.ConsecutiveFails, HasQuota: st.HasQuota,
		TotalGranted: st.TotalGranted, TotalUsed: st.TotalUsed, TotalAvailable: st.TotalAvailable,
		Currency: st.Currency, AccountType: st.AccountType,
		QuotaCheckedAt: st.QuotaCheckedAt, QuotaMessage: st.QuotaMessage,
	}
}
