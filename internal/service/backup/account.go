// account.go 备份账号管理：CRUD、连通性测试、内置本地账号初始化。
//
// 凭据以密文入库（secret.ContextBackupCredential 域）；视图层只回掩码。
package backup

import (
	"context"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// builtinLocalName 内置本地账号名。
const builtinLocalName = `localhost`

// ListAccounts 账号列表（凭据脱敏）。
func (s *Service) ListAccounts(query *backupdata.AccountQuery) ([]*backupdata.AccountView, error) {
	rows, err := s.accounts.List(query)
	if err != nil {
		return nil, err
	}
	views := make([]*backupdata.AccountView, 0, len(rows))
	for _, m := range rows {
		views = append(views, accountView(m))
	}
	return views, nil
}

// CreateAccount 新增账号（仅允许 S3；本地账号由系统内置）。
func (s *Service) CreateAccount(req *backupdata.AccountCreate) (*backupdata.AccountView, error) {
	if strings.EqualFold(req.Type, backupdata.AccountTypeLocal) {
		return nil, ErrLocalCreateForbidden
	}
	if !backupdata.ValidAccountType(req.Type) {
		return nil, backupdata.ErrInvalidAccountType
	}
	if err := validateS3(req.Endpoint, req.Bucket, req.AccessKey, req.SecretKey); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if strings.Compare(name, ``) == 0 || len(name) > 120 {
		return nil, backupdata.ErrInvalidAccountName
	}
	if _, err := s.accounts.GetByName(name); err == nil {
		return nil, ErrAccountNameExists
	}
	access, err := secret.Encrypt(req.AccessKey, secret.ContextBackupCredential)
	if err != nil {
		return nil, err
	}
	secretK, err := secret.Encrypt(req.SecretKey, secret.ContextBackupCredential)
	if err != nil {
		return nil, err
	}
	m := &backupdata.BackupAccount{
		Name:      name,
		Type:      backupdata.AccountTypeS3,
		Endpoint:  strings.TrimSpace(req.Endpoint),
		Region:    strings.TrimSpace(req.Region),
		Bucket:    strings.TrimSpace(req.Bucket),
		RootPath:  trimSlash(req.RootPath),
		AccessKey: access,
		SecretKey: secretK,
		PathStyle: req.PathStyle,
		Enabled:   true,
		Status:    backupdata.StatusUnknown,
		Remark:    strings.TrimSpace(req.Remark),
	}
	if err = s.accounts.Create(m); err != nil {
		return nil, err
	}
	return accountView(m), nil
}

// UpdateAccount 修改账号（凭据传空 = 保持不变）。
func (s *Service) UpdateAccount(req *backupdata.AccountUpdate) error {
	m, err := s.accounts.GetBy(req.Id)
	if err != nil {
		return err
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if strings.Compare(name, ``) == 0 || len(name) > 120 {
			return backupdata.ErrInvalidAccountName
		}
		m.Name = name
	}
	applyOptionalStrings(m, req)
	if req.PathStyle != nil {
		m.PathStyle = *req.PathStyle
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.Remark != nil {
		m.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.AccessKey != nil && strings.Compare(*req.AccessKey, ``) != 0 {
		enc, encErr := secret.Encrypt(*req.AccessKey, secret.ContextBackupCredential)
		if encErr != nil {
			return encErr
		}
		m.AccessKey = enc
		m.Status = backupdata.StatusUnknown
	}
	if req.SecretKey != nil && strings.Compare(*req.SecretKey, ``) != 0 {
		enc, encErr := secret.Encrypt(*req.SecretKey, secret.ContextBackupCredential)
		if encErr != nil {
			return encErr
		}
		m.SecretKey = enc
		m.Status = backupdata.StatusUnknown
	}
	return s.accounts.Update(m)
}

// applyOptionalStrings 应用字符串可选字段（S3 连接参数）。
func applyOptionalStrings(m *backupdata.BackupAccount, req *backupdata.AccountUpdate) {
	if req.Endpoint != nil {
		m.Endpoint = strings.TrimSpace(*req.Endpoint)
	}
	if req.Region != nil {
		m.Region = strings.TrimSpace(*req.Region)
	}
	if req.Bucket != nil {
		m.Bucket = strings.TrimSpace(*req.Bucket)
	}
	if req.RootPath != nil {
		m.RootPath = trimSlash(*req.RootPath)
	}
}

// DeleteAccount 删除账号（内置本地账号不可删除）。
func (s *Service) DeleteAccount(id uint) error {
	m, err := s.accounts.GetBy(id)
	if err != nil {
		return err
	}
	if m.IsLocal() {
		return ErrLocalBuiltin
	}
	return s.accounts.Delete(id)
}

// TestAccount 测试已保存账号的连通性并回写状态。
func (s *Service) TestAccount(id uint) (*backupdata.TestResult, error) {
	m, err := s.accounts.GetBy(id)
	if err != nil {
		return nil, err
	}
	result := probeAccount(m)
	s.refreshAccountStatus(m, result)
	return result, nil
}

// TestAccountForm 测试表单中的账号（未保存，用于「先测试再保存」）。
func (s *Service) TestAccountForm(req *backupdata.AccountCreate) (*backupdata.TestResult, error) {
	m := &backupdata.BackupAccount{
		Type:      req.Type,
		Endpoint:  strings.TrimSpace(req.Endpoint),
		Region:    strings.TrimSpace(req.Region),
		Bucket:    strings.TrimSpace(req.Bucket),
		RootPath:  trimSlash(req.RootPath),
		AccessKey: req.AccessKey,
		SecretKey: req.SecretKey,
		PathStyle: req.PathStyle,
	}
	return probeAccount(m), nil
}

// probeAccount 构建存储并探测连通性。
func probeAccount(m *backupdata.BackupAccount) *backupdata.TestResult {
	st, err := NewStorage(m)
	if err != nil {
		return &backupdata.TestResult{Ok: false, Message: err.Error()}
	}
	prober, ok := st.(Prober)
	if !ok {
		return &backupdata.TestResult{Ok: true, Message: `存储可用`}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = prober.Probe(ctx); err != nil {
		return &backupdata.TestResult{Ok: false, Message: err.Error()}
	}
	return &backupdata.TestResult{Ok: true, Message: `连接成功`}
}

// refreshAccountStatus 回写账号连通性状态（best-effort，失败不阻断）。
func (s *Service) refreshAccountStatus(m *backupdata.BackupAccount, result *backupdata.TestResult) {
	if result.Ok {
		m.Status = backupdata.StatusSuccess
	} else {
		m.Status = backupdata.StatusFailed
	}
	m.StatusMsg = result.Message
	if err := s.accounts.Update(m); err != nil {
		loggerAccountStatus(m.Id, err)
	}
}

// EnsureLocal 初始化内置本地账号（幂等：已存在即跳过）。
func (s *Service) EnsureLocal() error {
	if _, err := s.accounts.GetByName(builtinLocalName); err == nil {
		return nil
	}
	m := &backupdata.BackupAccount{
		Name:     builtinLocalName,
		Type:     backupdata.AccountTypeLocal,
		RootPath: backupRoot(),
		Enabled:  true,
		Status:   backupdata.StatusSuccess,
		Remark:   `系统内置本地备份账号`,
	}
	return s.accounts.Create(m)
}

// accountView 实体 → 脱敏视图。
func accountView(m *backupdata.BackupAccount) *backupdata.AccountView {
	return &backupdata.AccountView{
		Id:              m.Id,
		Name:            m.Name,
		Type:            m.Type,
		Endpoint:        m.Endpoint,
		Region:          m.Region,
		Bucket:          m.Bucket,
		RootPath:        m.RootPath,
		AccessKeyMasked: backupdata.MaskKey(m.AccessKey),
		HasCredential:   strings.Compare(m.AccessKey, ``) != 0,
		PathStyle:       m.PathStyle,
		Enabled:         m.Enabled,
		Status:          m.Status,
		StatusMsg:       m.StatusMsg,
		Remark:          m.Remark,
		Created:         m.Created,
	}
}
