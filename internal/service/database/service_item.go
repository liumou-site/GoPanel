// service_item.go 数据库实例创建与更新（先连接校验再落库）。
package database

import (
	"errors"
	"fmt"
	"strings"

	database "cnb.cool/liumou_site/Panel/GoPanel/internal/model/database"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
)

// Create 创建实例（先连接校验再落库）。
func (s *Service) Create(req *database.DatabaseCreate) (*database.DatabaseView, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == `` || req.Username == `` {
		return nil, ErrInvalidInput
	}
	if !database.ValidType(req.Type) {
		return nil, ErrUnsupportedType
	}
	if !database.ValidFrom(req.From) {
		return nil, fmt.Errorf(`%w: 不支持的实例来源 %s（local=本机容器 / host=宿主机安装 / remote=远程）`, ErrInvalidInput, req.From)
	}
	// 远程实例必须提供密码；本机容器/宿主机安装的免密服务允许留空
	// （是否真的免密由连接测试判定）
	if req.Password == `` && req.From == database.FromRemote {
		return nil, ErrPasswordEmpty
	}
	if _, err := s.repo.GetByName(req.Name); err == nil {
		return nil, ErrConflict
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	// 本机容器实例：管理命令走容器内 exec，Address 是容器名，
	// 不能按 TCP 连接测试 → 校验容器存在且运行中；
	// 其余来源按给出的连接信息做真实连接测试
	if req.From == database.FromLocal {
		if err := verifyLocalContainer(req.Address); err != nil {
			return nil, err
		}
	} else if err := s.Check(&database.DBCheck{
		Type: req.Type, Address: req.Address, Port: req.Port, InitialDB: req.InitialDB,
		Username: req.Username, Password: req.Password, SSL: req.SSL,
		RootCert: req.RootCert, ClientKey: req.ClientKey, ClientCert: req.ClientCert,
		SkipVerify: req.SkipVerify, Timeout: req.Timeout,
	}); err != nil {
		return nil, err
	}
	item := &database.Database{
		Name: req.Name, Type: req.Type, From: req.From, Version: req.Version,
		Address: req.Address, Port: req.Port, InitialDB: req.InitialDB,
		Username: req.Username, SSL: req.SSL, ServiceUnit: req.ServiceUnit,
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
	if err := s.repo.Create(item); err != nil {
		return nil, err
	}
	return toDatabaseView(item), nil
}

// Update 更新实例（密码/证书留空沿用原值）。
func (s *Service) Update(req *database.DatabaseUpdate) (*database.DatabaseView, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: req.Uuid})
	if err != nil {
		return nil, ErrNotFound
	}
	if req.Type != `` {
		item.Type = req.Type
	}
	if req.Version != `` {
		item.Version = req.Version
	}
	if req.Address != `` {
		item.Address = req.Address
	}
	if req.Port != 0 {
		item.Port = req.Port
	}
	if req.InitialDB != `` {
		item.InitialDB = req.InitialDB
	}
	if req.Username != `` {
		item.Username = req.Username
	}
	if req.ServiceUnit != `` {
		item.ServiceUnit = strings.TrimSpace(req.ServiceUnit)
	}
	if req.Password != `` {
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
	if req.Description != `` {
		item.Description = req.Description
	}
	if req.RootCert != `` {
		item.RootCert, _ = encryptValue(req.RootCert)
	}
	if req.ClientKey != `` {
		item.ClientKey, _ = encryptValue(req.ClientKey)
	}
	if req.ClientCert != `` {
		item.ClientCert, _ = encryptValue(req.ClientCert)
	}
	// 连接校验（用最新凭据）
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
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
	if err := s.repo.Update(item); err != nil {
		return nil, err
	}
	return toDatabaseView(item), nil
}
