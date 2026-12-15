// service.go 数据库实例服务：类型定义、错误哨兵与实例查询。
package database

import (
	"errors"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// 业务错误哨兵。
var (
	// ErrInvalidInput 参数不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrConflict 名称冲突
	ErrConflict = errors.New(`实例名称已存在`)
	// ErrNotFound 记录不存在
	ErrNotFound = errors.New(`数据库实例不存在`)
	// ErrUnsupportedType 不支持的数据库类型
	ErrUnsupportedType = errors.New(`不支持的数据库类型`)
	// ErrPasswordEmpty 密码缺失
	ErrPasswordEmpty = errors.New(`密码不能为空`)
)

// Service 数据库实例服务。
type Service struct {
	repo     *dbrepo.Repo        // 实例记录数据访问
	mysql    *dbrepo.MysqlRepo   // MySQL 库记录数据访问
	pg       *dbrepo.PgRepo      // PostgreSQL 库记录数据访问
	mongo    *dbrepo.MongoRepo   // MongoDB 库记录数据访问
	user     *dbrepo.UserRepo    // 数据库账号数据访问
	grant    *dbrepo.GrantRepo   // 账号授权记录数据访问
	commands *dbrepo.CommandRepo // 终端快捷命令数据访问
	bsvc     *BackupService      // 备份恢复子服务
}

// New 创建实例服务。
func New() *Service {
	s := &Service{
		repo:     dbrepo.New(),
		mysql:    dbrepo.NewMysql(),
		pg:       dbrepo.NewPg(),
		mongo:    dbrepo.NewMongo(),
		user:     dbrepo.NewUser(),
		grant:    dbrepo.NewGrant(),
		commands: dbrepo.NewCommand(),
	}
	s.bsvc = NewBackupService(s)
	return s
}

// Svc 包级单例（路由装配直接引用，与 docker/firewall 等域一致）。
var Svc = New()

// encryptValue 加密敏感字段（空值原样返回）。
func encryptValue(plain string) (string, error) {
	return secret.Encrypt(plain, secret.ContextDatabaseCredential)
}

// decryptValue 解密敏感字段。
func decryptValue(stored string) (string, error) {
	return secret.Decrypt(stored, secret.ContextDatabaseCredential)
}

// Search 分页查询实例。
func (s *Service) Search(query *database.QueryRequest) ([]*database.DatabaseView, int64, error) {
	if query == nil {
		query = &database.QueryRequest{Page: 1, Size: 20}
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size == 0 {
		query.Size = 20
	}
	rows, total, err := s.repo.List(query)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*database.DatabaseView, 0, len(rows))
	for _, r := range rows {
		fillLegacyEngineView(r)
		views = append(views, toDatabaseView(r))
	}
	return views, total, nil
}

// DecryptInstancePassword 解密实例管理密码（明文仅用于后端连接与商店应用
// 安装注入，不回传前端；免密实例返回空串）。
func (s *Service) DecryptInstancePassword(item *database.Database) (string, error) {
	if item == nil {
		return ``, ErrNotFound
	}
	return decryptValue(item.Password)
}

// Options 按类型列出实例（下拉选项）。
func (s *Service) Options(dbType string) ([]*database.DatabaseOption, error) {
	rows, err := s.repo.ListAll(dbType)
	if err != nil {
		return nil, err
	}
	options := make([]*database.DatabaseOption, 0, len(rows))
	for _, r := range rows {
		options = append(options, &database.DatabaseOption{
			Uuid:     r.Uuid,
			Type:     r.Type,
			From:     r.From,
			Name:     r.Name,
			Address:  r.Address,
			Engine:   r.Engine,
			Port:     r.Port,
			Version:  r.Version,
			Username: r.Username,
		})
	}
	return options, nil
}
