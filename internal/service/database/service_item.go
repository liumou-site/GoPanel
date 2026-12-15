// service_item.go 数据库实例创建与更新（先连接校验再落库）。
package database

import (
	"errors"
	"fmt"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// validateCreate 创建入参校验：必填字段由类型的字段定义决定（见 model.FieldsOf）。
func validateCreate(req *database.DatabaseCreate) error {
	fields := database.FieldsOf(req.Type)
	if strings.Compare(req.Name, ``) == 0 || (fields.Username && strings.Compare(strings.TrimSpace(req.Username), ``) == 0) {
		return ErrInvalidInput
	}
	if !database.ValidType(req.Type) {
		return ErrUnsupportedType
	}
	if !database.ValidFrom(req.From) {
		return fmt.Errorf(`%w: 不支持的实例来源 %s（local=本机容器 / host=宿主机安装 / remote=远程）`, ErrInvalidInput, req.From)
	}
	// 远程 SQL/MongoDB 实例必须提供密码；缓存类（Redis/Valkey）常免密部署，
	// 本机容器/宿主机安装的免密服务同样允许留空（由连接测试判定是否真的免密）
	if strings.Compare(req.Password, ``) == 0 && strings.Compare(req.From, database.FromRemote) == 0 && fields.PasswordRequiredForRemote {
		return ErrPasswordEmpty
	}
	return nil
}

// Create 创建实例（先连接校验再落库）。
func (s *Service) Create(req *database.DatabaseCreate) (*database.DatabaseView, error) {
	req.Name = strings.TrimSpace(req.Name)
	if err := validateCreate(req); err != nil {
		return nil, err
	}
	if _, err := s.repo.GetByName(req.Name); err == nil {
		return nil, ErrConflict
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	// 本机容器实例：管理命令走容器内 exec，Address 是容器名，
	// 不能按 TCP 连接测试 → 校验容器存在且运行中；
	// 其余来源按给出的连接信息做真实连接测试
	if strings.Compare(req.From, database.FromLocal) == 0 {
		target, verr := verifyLocalContainer(req.Address, req.EngineEndpoint)
		if verr != nil {
			return nil, verr
		}
		applyEngineTarget(req, target)
	} else if err := s.Check(&database.DBCheck{
		Type: req.Type, Address: req.Address, Port: req.Port, InitialDB: req.InitialDB,
		Username: req.Username, Password: req.Password, SSL: req.SSL,
		RootCert: req.RootCert, ClientKey: req.ClientKey, ClientCert: req.ClientCert,
		SkipVerify: req.SkipVerify, Timeout: req.Timeout,
	}); err != nil {
		return nil, err
	}
	item, err := s.buildItem(req)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(item); err != nil {
		return nil, err
	}
	return toDatabaseView(item), nil
}

// applyEngineTarget 用真实解析结果覆盖表单里的引擎字段（不信任前端传值）。
func applyEngineTarget(req *database.DatabaseCreate, target containersvc.RuntimeTarget) {
	req.Engine = target.Kind
	req.EngineOwner = target.Owner
	req.EngineEndpoint = target.Endpoint
}

// CreateDirect 创建实例（跳过容器存在性 / 连接测试直接落库）：
// 商店安装的数据库应用在容器仍在初始化等场景下连接测试不通过时兜底登记，
// 避免自动纳管静默丢失；其余校验与加密逻辑与 Create 一致。
func (s *Service) CreateDirect(req *database.DatabaseCreate) (*database.DatabaseView, error) {
	req.Name = strings.TrimSpace(req.Name)
	if err := validateCreate(req); err != nil {
		return nil, err
	}
	// 直写场景（商店安装容器仍在初始化）不因探测失败阻断登记；能解析到
	// 归属引擎时补全标签，解析不到留空，后续编辑/监控会再自动识别。
	if strings.Compare(req.From, database.FromLocal) == 0 && strings.Compare(req.EngineEndpoint, ``) == 0 {
		if target, terr := containersvc.ResolveContainerTarget(req.Address); terr == nil {
			applyEngineTarget(req, target)
		}
	}
	item, err := s.buildItem(req)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(item); err != nil {
		return nil, err
	}
	return toDatabaseView(item), nil
}

// buildItem 构造实例记录：规范化默认值并加密敏感字段（密码 / 证书）
func (s *Service) buildItem(req *database.DatabaseCreate) (*database.Database, error) {
	item := &database.Database{
		Name: req.Name, Type: req.Type, From: req.From, Version: req.Version,
		Address: req.Address, Port: req.Port, InitialDB: req.InitialDB,
		Username: req.Username, SSL: req.SSL, ServiceUnit: req.ServiceUnit,
		Engine: req.Engine, EngineOwner: req.EngineOwner, EngineEndpoint: req.EngineEndpoint,
		RootCert: req.RootCert, ClientKey: req.ClientKey, ClientCert: req.ClientCert,
		SkipVerify: req.SkipVerify, Timeout: req.Timeout, Description: req.Description,
	}
	item.ApplyDefaults()
	enc, err := encryptValue(req.Password)
	if err != nil {
		return nil, err
	}
	item.Password = enc
	item.RootCert, _ = encryptValue(req.RootCert)
	item.ClientKey, _ = encryptValue(req.ClientKey)
	item.ClientCert, _ = encryptValue(req.ClientCert)
	return item, nil
}

// Update 更新实例（密码/证书留空沿用原值）。
func (s *Service) Update(req *database.DatabaseUpdate) (*database.DatabaseView, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: req.Uuid})
	if err != nil {
		return nil, ErrNotFound
	}
	oldAddress := item.Address
	if strings.Compare(req.Type, ``) != 0 {
		item.Type = req.Type
	}
	if strings.Compare(req.Version, ``) != 0 {
		item.Version = req.Version
	}
	if strings.Compare(req.Address, ``) != 0 {
		item.Address = req.Address
	}
	if req.Port != 0 {
		item.Port = req.Port
	}
	if strings.Compare(req.InitialDB, ``) != 0 {
		item.InitialDB = req.InitialDB
	}
	if strings.Compare(req.Username, ``) != 0 {
		item.Username = req.Username
	}
	if strings.Compare(req.ServiceUnit, ``) != 0 {
		item.ServiceUnit = strings.TrimSpace(req.ServiceUnit)
	}
	if strings.Compare(req.Password, ``) != 0 {
		enc, err := encryptValue(req.Password)
		if err != nil {
			return nil, err
		}
		item.Password = enc
	}
	item.SSL = req.SSL
	item.SkipVerify = req.SkipVerify
	if req.Timeout != 0 {
		item.Timeout = req.Timeout
	}
	if strings.Compare(req.Description, ``) != 0 {
		item.Description = req.Description
	}
	if strings.Compare(req.RootCert, ``) != 0 {
		item.RootCert, _ = encryptValue(req.RootCert)
	}
	if strings.Compare(req.ClientKey, ``) != 0 {
		item.ClientKey, _ = encryptValue(req.ClientKey)
	}
	if strings.Compare(req.ClientCert, ``) != 0 {
		item.ClientCert, _ = encryptValue(req.ClientCert)
	}
	// 连接校验（用最新凭据）：本机容器走归属引擎 inspect，不按 TCP 连接；
	// 地址未变时沿用记录端点，避免同名容器跨引擎时解析歧义。
	if strings.EqualFold(item.From, database.FromLocal) {
		endpoint := req.EngineEndpoint
		if strings.Compare(endpoint, ``) == 0 && strings.Compare(item.Address, oldAddress) == 0 {
			endpoint = item.EngineEndpoint
		}
		target, verr := verifyLocalContainer(item.Address, endpoint)
		if verr != nil {
			return nil, verr
		}
		item.Engine = target.Kind
		item.EngineOwner = target.Owner
		item.EngineEndpoint = target.Endpoint
	} else {
		pass, perr := decryptValue(item.Password)
		if perr != nil {
			return nil, perr
		}
		rootCert, _ := decryptValue(item.RootCert)
		clientKey, _ := decryptValue(item.ClientKey)
		clientCert, _ := decryptValue(item.ClientCert)
		if err := s.ping(DBInfo{
			Type: item.Type, Address: item.Address, Port: item.Port, InitialDB: item.InitialDB,
			Username: item.Username, Password: pass, SSL: item.SSL,
			RootCert: rootCert, ClientKey: clientKey, ClientCert: clientCert,
			SkipVerify: item.SkipVerify, Timeout: item.Timeout,
		}); err != nil {
			return nil, err
		}
	}
	if err := s.repo.Update(item); err != nil {
		return nil, err
	}
	return toDatabaseView(item), nil
}
