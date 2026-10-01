// ops.go DNS 账号业务操作：列表 / 详情 / 新增 / 编辑 / 删除。
package dnsaccount

import (
	"errors"

	dnsaccountdata "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// List 分页查询账号
func (s *Service) List(query *dnsaccountdata.QueryRequest) ([]*View, int64, error) {
	query.Normalize()
	rows, total, err := dnsaccountRepo.List(query)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*View, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewView(row))
	}
	return views, total, nil
}

// Get 查询单个账号
func (s *Service) Get(id uint) (*View, error) {
	m, err := s.load(id)
	if err != nil {
		return nil, err
	}
	return NewView(m), nil
}

// Create 新增账号（凭据加密落库）
func (s *Service) Create(in *Input) (*View, error) {
	normalizeInput(in)
	if in.Name == `` || !dnsaccountdata.ValidProvider(in.Provider) {
		return nil, ErrInvalidInput
	}
	if err := ensureCredential(in, nil); err != nil {
		return nil, err
	}
	exists, err := dnsaccountRepo.Count(&dnsaccountdata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrConflict
	}
	m, err := buildModel(in, nil)
	if err != nil {
		return nil, err
	}
	m.ApplyDefaults()
	if err := dnsaccountRepo.Create(m); err != nil {
		logger.Error(`新增 DNS 账号失败`, zap.String(`name`, m.Name), zap.Error(err))
		return nil, err
	}
	logger.Info(`新增 DNS 账号成功`,
		zap.Uint(`id`, m.Id), zap.String(`name`, m.Name), zap.String(`provider`, m.Provider))
	return NewView(m), nil
}

// Update 编辑账号（凭据留空表示沿用原值）
func (s *Service) Update(id uint, in *Input) (*View, error) {
	old, err := s.load(id)
	if err != nil {
		return nil, err
	}
	normalizeInput(in)
	if in.Name == `` || !dnsaccountdata.ValidProvider(in.Provider) {
		return nil, ErrInvalidInput
	}
	if err := ensureCredential(in, old); err != nil {
		return nil, err
	}
	if in.Name != old.Name {
		exists, err := dnsaccountRepo.Count(&dnsaccountdata.QueryRequest{Name: &in.Name})
		if err != nil {
			return nil, err
		}
		if exists > 0 {
			return nil, ErrConflict
		}
	}
	m, err := buildModel(in, old)
	if err != nil {
		return nil, err
	}
	m.Id = id
	m.Created = old.Created
	if err := dnsaccountRepo.Update(m); err != nil {
		logger.Error(`更新 DNS 账号失败`, zap.Uint(`id`, id), zap.Error(err))
		return nil, err
	}
	logger.Info(`更新 DNS 账号成功`,
		zap.Uint(`id`, id), zap.String(`name`, m.Name), zap.String(`provider`, m.Provider))
	return NewView(m), nil
}

// Delete 删除账号
func (s *Service) Delete(id uint) error {
	if _, err := s.load(id); err != nil {
		return err
	}
	if err := dnsaccountRepo.Delete(id); err != nil {
		return err
	}
	logger.Info(`删除 DNS 账号成功`, zap.Uint(`id`, id))
	return nil
}

// load 读取账号并把「未找到」翻译为服务层错误
func (s *Service) load(id uint) (*dnsaccountdata.Account, error) {
	m, err := dnsaccountRepo.GetBy(&dnsaccountdata.QueryRequest{ID: &id})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// BuildModelForTest 测试辅助：按入参构建模型（含凭据加密）
func BuildModelForTest(in *Input, old *dnsaccountdata.Account) (*dnsaccountdata.Account, error) {
	normalizeInput(in)
	m, err := buildModel(in, old)
	if err != nil {
		return nil, err
	}
	m.ApplyDefaults()
	return m, nil
}
