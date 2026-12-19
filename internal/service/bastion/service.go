package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"
)

// Service 堡垒机主机管理服务
type Service struct{}

// NewService 构建服务实例
func NewService() *Service { return &Service{} }

// List 分页查询主机（返回去除凭据的视图）
func (s *Service) List(query *bastiondata.QueryRequest) ([]*HostView, int64, error) {
	rows, total, err := sshhrepo.New().List(query)
	if err != nil {
		return nil, 0, err
	}
	return NewHostViews(rows), total, nil
}

// Groups 已使用的分组列表
func (s *Service) Groups() ([]string, error) {
	groups, err := sshhrepo.New().Groups()
	if err != nil {
		return nil, err
	}
	if groups == nil {
		groups = []string{}
	}
	return groups, nil
}

// Get 查询单台主机（视图，不含凭据）
func (s *Service) Get(uuid string) (*HostView, error) {
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: uuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return NewHostView(m), nil
}

// Status 堡垒机概览（主机数量分布 + 安全码状态 + 功能开关状态）。
// 功能关闭时只返回开关与宿主机终端开启指引，不读取主机清单，避免暴露无关资产信息。
func (s *Service) Status() (*StatusView, error) {
	if !FeatureEnabled() {
		return &StatusView{
			Enabled:        false,
			ConfigFile:     FeatureConfigFile(),
			DisabledReason: FeatureDisabledMessage(),
		}, nil
	}
	rows, _, err := sshhrepo.New().List(&bastiondata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	view := &StatusView{Enabled: true, ConfigFile: FeatureConfigFile(), Total: len(rows)}
	for _, m := range rows {
		switch m.Status {
		case `online`:
			view.Online++
		case `offline`:
			view.Offline++
		default:
			view.Unknown++
		}
	}
	cur := currentSecurity()
	view.Security = SecurityView{Enabled: cur.Enabled, UpdatedAt: cur.UpdatedAt}
	return view, nil
}

// Create 新增主机（名称唯一，凭据加密落库）。
// RememberCredential 为 false 时跳过凭据必填校验且不落任何凭据（连接时手动输入）；
// AllowEmptyCredential 为真时同样跳过校验（主机清单导入场景），
// 此时主机仅登记地址与用户，需用户后续补录密码 / 私钥。
func (s *Service) Create(in *HostInput) (*HostView, error) {
	normalizeInput(in)
	if err := in.Validate(); err != nil {
		return nil, err
	}
	// 本机私钥：读盘填入 PrivateKey，后续与粘贴私钥走同一条加密落库路径
	if err := resolveLocalKey(in); err != nil {
		return nil, err
	}
	if in.rememberCredential() && !in.AllowEmptyCredential {
		if err := s.ensureCredential(in, true); err != nil {
			return nil, err
		}
	}
	exists, err := sshhrepo.New().Count(&bastiondata.QueryRequest{Name: &in.Name})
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
	if err := sshhrepo.New().Create(m); err != nil {
		logger.Error(`新增 SSH 主机失败`, zap.String(`name`, m.Name), zap.Error(err))
		return nil, err
	}
	logger.Info(`新增 SSH 主机成功`,
		zap.Uint(`id`, m.Id), zap.String(`name`, m.Name),
		zap.String(`host`, m.Host), zap.String(`auth`, m.AuthType))
	return NewHostView(m), nil
}

// Update 编辑主机；凭据字段留空表示沿用原值
func (s *Service) Update(uuid string, in *HostInput) (*HostView, error) {
	old, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: uuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	normalizeInput(in)
	if err := in.Validate(); err != nil {
		return nil, err
	}
	// 本机私钥：读盘填入 PrivateKey（未选本机私钥时保持原逻辑）
	if err := resolveLocalKey(in); err != nil {
		return nil, err
	}
	// 名称唯一性（排除自身）
	exists, err := sshhrepo.New().Count(&bastiondata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 && strings.Compare(old.Name, in.Name) != 0 {
		return nil, ErrConflict
	}
	if err := s.ensureCredential(in, false); err != nil {
		return nil, err
	}
	m, err := buildModel(in, old)
	if err != nil {
		return nil, err
	}
	m.Id = old.Id
	m.Uuid = uuid
	if err := sshhrepo.New().Update(m); err != nil {
		logger.Error(`更新 SSH 主机失败`, zap.String(`uuid`, uuid), zap.Error(err))
		return nil, err
	}
	logger.Info(`更新 SSH 主机成功`, zap.String(`uuid`, uuid), zap.String(`name`, m.Name))
	return NewHostView(m), nil
}

// Delete 删除主机
// Passphrase 读取主机已托管的私钥口令（解密；未设置返回空串）。
func (s *Service) Passphrase(uuid string) (string, error) {
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: uuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return ``, ErrNotFound
		}
		return ``, err
	}
	return DecryptCredential(m.Passphrase)
}

func (s *Service) Delete(uuid string) error {
	if _, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: uuid}); err != nil {
		if err == berrors.ErrNotFound {
			return ErrNotFound
		}
		return err
	}
	if err := sshhrepo.New().Delete(&bastiondata.QueryRequest{Uuid: uuid}); err != nil {
		logger.Error(`删除 SSH 主机失败`, zap.String(`uuid`, uuid), zap.Error(err))
		return err
	}
	logger.Info(`删除 SSH 主机成功`, zap.String(`uuid`, uuid))
	return nil
}

// Check 使用托管凭据检测指定主机连通性并回写状态。
// 主机未托管凭据（「连接时输入」或导入后缺凭据）时无法自动检测，返回 ErrCredentialMissing。
func (s *Service) Check(uuid string) (*CheckResult, error) {
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: uuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if !m.HasCredential() {
		return nil, ErrCredentialMissing
	}
	cred, err := DecryptHostCredentials(m)
	if err != nil {
		_ = sshhrepo.New().UpdateStatus(uuid, `offline`, err.Error())
		return nil, err
	}
	result, err := CheckConnectivity(cred)
	if err != nil {
		msg := err.Error()
		_ = sshhrepo.New().UpdateStatus(uuid, `offline`, msg)
		logger.Warn(`SSH 主机连通性检测失败`,
			zap.String(`uuid`, uuid), zap.String(`name`, m.Name), zap.String(`host`, m.Host), zap.Error(err))
		return &CheckResult{Status: `offline`, Message: msg}, nil
	}
	_ = sshhrepo.New().UpdateStatus(uuid, `online`, ``)
	logger.Info(`SSH 主机在线`, zap.String(`uuid`, uuid), zap.String(`name`, m.Name))
	return result, nil
}

// CheckAll 检测全部主机连通性（供监控周期任务调用）
func (s *Service) CheckAll() {
	if _, err := sshhrepo.New().Count(nil); err != nil {
		return
	}
	rows, _, err := sshhrepo.New().List(&bastiondata.QueryRequest{Size: -1})
	if err != nil {
		return
	}
	for _, m := range rows {
		// 未托管凭据的主机无法自动检测，跳过（避免被周期任务反复置为离线）
		if !m.HasCredential() {
			continue
		}
		_, _ = s.Check(m.Uuid)
	}
}

// 保证凭据齐备：新增时必须提供；编辑时留空则沿用旧值（旧值已在 buildModel 中回填）
func (s *Service) ensureCredential(in *HostInput, isCreate bool) error {
	if !isCreate {
		return nil // 编辑场景由 buildModel 回填旧凭据后再统一校验
	}
	switch in.AuthType {
	case bastiondata.AuthPassword:
		if strings.Compare(strings.TrimSpace(in.Password), ``) == 0 {
			return ErrCredentialMissing
		}
	case bastiondata.AuthKey:
		if strings.Compare(strings.TrimSpace(in.PrivateKey), ``) == 0 {
			return ErrCredentialMissing
		}
	}
	return nil
}
