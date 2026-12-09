// service_extra.go 数据库实例删除、容器探测、视图转换与备份转发。
package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

// Get 按名称取实例。
func (s *Service) Get(name string) (*database.Database, error) {
	return s.repo.GetByName(name)
}

// GetByUuid 按全局标识取实例。
func (s *Service) GetByUuid(uuid string) (*database.Database, error) {
	return s.repo.GetByUuid(uuid)
}

// Delete 删除实例（级联清理库记录/账号/授权）。
func (s *Service) Delete(req *database.DatabaseDelete) error {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: req.Uuid})
	if err != nil || strings.Compare(item.Uuid, ``) == 0 {
		return ErrNotFound
	}
	return s.deleteByInstance(item, req.ForceDelete)
}

// deleteByInstance 按实例UUID删除并级联清理关联数据。
func (s *Service) deleteByInstance(item *database.Database, force bool) error {
	typ := database.NormalizeType(item.Type)
	// 级联清理：库记录 / 账号 / 授权（全部按实例 uuid）
	cleanup := func() error {
		if err := s.user.DeleteByInstance(typ, item.Uuid); err != nil {
			return err
		}
		if err := s.grant.DeleteByInstance(typ, item.Uuid); err != nil {
			return err
		}
		switch typ {
		case database.TypeMySQL:
			return s.mysql.DeleteByInstance(item.Uuid)
		case database.TypePostgresql:
			return s.pg.DeleteByInstance(item.Uuid)
		case database.TypeMongodb:
			return s.mongo.DeleteByInstance(item.Uuid)
		default:
			return nil
		}
	}
	if err := cleanup(); err != nil && !force {
		return err
	}
	if err := s.repo.Delete(item.Uuid); err != nil && !force {
		return err
	}
	return nil
}

// ContainerDetect 探测本机数据库容器（含从容器详情解析的管理凭据）。
func (s *Service) ContainerDetect(dbType string) ([]database.ContainerInfo, error) {
	probes, err := listDatabaseContainers(dbType)
	if err != nil {
		return nil, err
	}
	out := make([]database.ContainerInfo, 0, len(probes))
	for _, p := range probes {
		out = append(out, database.ContainerInfo{
			ContainerName: p.ContainerName,
			Image:         p.Image,
			Port:          p.Port,
			State:         p.State,
			Username:      p.Username,
			Password:      p.Password,
			InitialDB:     p.InitialDB,
		})
	}
	return out, nil
}

// verifyLocalContainer 校验本机容器存在且正在运行（local 实例创建前置校验）。
//
// 两种失败分开成码：「容器不存在」要用户改容器名，「容器没跑」要用户去启动它 ——
// 合成一句「容器不可用」等于把下一步该做什么又推回给用户。
// Docker 引擎连不上（面板没权限 / socket 不通）另算：那不是容器的问题，
// 保持公开错原文，交给上层按内部错误处理。
func verifyLocalContainer(name string) error {
	if strings.Compare(strings.TrimSpace(name), ``) == 0 {
		return ErrInvalidInput
	}
	dcli, err := newDockerClient()
	if err != nil {
		return err
	}
	defer func() { _ = dcli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := dcli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		if isContainerMissing(err) {
			return berrors.Wrap(berrors.CodeDatabaseContainerNotFound,
				fmt.Sprintf(`本机容器 %s 不存在，请检查容器名，或把实例来源改为「远程」/「宿主机安装」`, name), err)
		}
		return fmt.Errorf(`读取本机容器 %s 信息失败（Docker 不可达）: %w`, name, err)
	}
	if !info.Container.State.Running {
		return berrors.New(berrors.CodeDatabaseContainerNotRunning,
			fmt.Sprintf(`本机容器 %s 未运行，请先在容器页启动它后重试`, name))
	}
	return nil
}

// isContainerMissing 判断 inspect 的报错是否为「容器不存在」。
//
// Docker 对不存在的容器回 `No such container: xxx`（errdefs.IsNotFound 亦成立）；
// 用 errdefs 判定优先，文本兜底 —— 客户端库小版本换措辞时不至于漏判。
func isContainerMissing(err error) bool {
	if errdefs.IsNotFound(err) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, `no such container`) || strings.Contains(text, `not found`)
}

// Backups 备份文件列表（转发）。
func (s *Service) Backups(dbType, instance string) ([]*database.BackupFileView, error) {
	return s.bsvc.List(dbType, instance)
}

// Backup 执行备份（转发）。
func (s *Service) Backup(req *database.BackupCreate) (string, error) {
	return s.bsvc.Create(req)
}

// Recover 备份恢复（转发）。
func (s *Service) Recover(req *database.BackupRecover) error {
	return s.bsvc.Recover(req)
}

// BackupDelete 删除备份文件（转发）。
func (s *Service) BackupDelete(dbType, instance, fileName string) error {
	return s.bsvc.Delete(dbType, instance, fileName)
}

// toDatabaseView 实体转视图（密码不回传）。
func toDatabaseView(m *database.Database) *database.DatabaseView {
	return &database.DatabaseView{
		Id:          m.Id,
		Uuid:        m.Uuid,
		Name:        m.Name,
		Type:        m.Type,
		From:        m.From,
		Version:     m.Version,
		Address:     m.Address,
		Port:        m.Port,
		InitialDB:   m.InitialDB,
		Username:    m.Username,
		HasPassword: strings.Compare(m.Password, ``) != 0,
		ServiceUnit: m.ServiceUnit,
		SSL:         m.SSL,
		SkipVerify:  m.SkipVerify,
		Timeout:     m.Timeout,
		Description: m.Description,
		Created:     m.Created,
		Updated:     m.Updated,
	}
}
