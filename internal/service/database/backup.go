// backup.go 数据库备份与恢复。
//
// 备份目录：工作目录 data/backup/database/<type>/<instance>/。
//   - MySQL/PostgreSQL/MongoDB 本地容器：容器内 dump 工具（argv 直传，不经 shell）
//   - 远程实例：本机命令行 dump 工具（mysqldump/pg_dump/mongodump，缺失报错）
//   - Redis：本地容器触发 SAVE 后从容器复制 dump.rdb；远程暂不支持
//
// 安全约定（ISSUE #213 延续，2026-09 加固）：
//   - 库名 / 实例名 / 备份文件名一律先过 safeName 白名单校验，杜绝路径穿越；
//   - 凭据经环境变量（MYSQL_PWD / PGPASSWORD）或临时配置文件（MongoDB URI）传递，
//     绝不进 argv（ps 不可见）；
//   - 容器内命令一律以 argv 数组直传 Docker API，不经 sh -c（无 shell 注入面），
//     压缩 / 解压在进程内完成。
package database

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"go.uber.org/zap"
)

// safeNameRE 合法名称字符集：字母 / 数字 / 下划线 / 连字符 / 点。
var safeNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// charsetRE 字符集名称字符集：字母 / 数字 / 下划线（utf8mb4、latin1 等）。
var charsetRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// collationRE 排序规则字符集：字母 / 数字 / 下划线（utf8mb4_general_ci 等）。
var collationRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// validCharset 校验字符集名称。
func validCharset(format string) bool {
	return len(format) <= 64 && charsetRE.MatchString(format)
}

// validCollation 校验排序规则名称。
func validCollation(collation string) bool {
	return len(collation) <= 64 && collationRE.MatchString(collation)
}

// safeName 校验库名 / 实例名 / 备份文件名：仅限白名单字符、不含连续点（防 ..）、长度受限。
// 空串不合法（调用方按业务语义单独处理「空 = 整实例」）。
func safeName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 128 {
		return false
	}
	if strings.Contains(name, `..`) {
		return false
	}
	return safeNameRE.MatchString(name)
}

// BackupService 备份服务。
type BackupService struct {
	svc *Service // 数据库管理服务（实例/库/账号操作复用）
}

// NewBackupService 创建备份服务。
func NewBackupService(s *Service) *BackupService { return &BackupService{svc: s} }

// backupDir 备份根目录。
func backupDir() string { return filepath.Join(`data`, `backup`, `database`) }

// instanceDir 实例备份目录。
func instanceDir(dbType, instance string) string {
	return filepath.Join(backupDir(), strings.ToLower(dbType), instance)
}

// Create 执行备份。
func (b *BackupService) Create(req *database.BackupCreate) (string, error) {
	item, err := b.svc.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ``, ErrNotFound
	}
	typ := database.NormalizeType(item.Type)
	if !safeName(item.Name) {
		return ``, ErrInvalidInput
	}
	// req.Name 为库名：空 = 整实例，`*` = 全库，其余必须过白名单（防路径穿越 / 注入）
	if strings.Compare(req.Name, ``) != 0 && strings.Compare(req.Name, `*`) != 0 && !safeName(req.Name) {
		return ``, ErrInvalidInput
	}
	if err := os.MkdirAll(instanceDir(typ, item.Name), 0o750); err != nil {
		return ``, err
	}
	ts := time.Now().Format(`20060102_150405`)
	fileBase := filepath.Join(instanceDir(typ, item.Name), fmt.Sprintf(`%s_%s`, req.Name, ts))
	switch typ {
	case database.TypeMySQL:
		return b.backupMysql(item, req.Name, fileBase)
	case database.TypePostgresql:
		return b.backupPg(item, req.Name, fileBase)
	case database.TypeRedis:
		return b.backupRedis(item, fileBase)
	case database.TypeMongodb:
		return b.backupMongo(item, req.Name, fileBase)
	default:
		return ``, ErrUnsupportedType
	}
}

// backupMysql MySQL 备份。
func (b *BackupService) List(dbType, instance string) ([]*database.BackupFileView, error) {
	if !safeName(instance) {
		return nil, ErrInvalidInput
	}
	dir := instanceDir(dbType, instance)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*database.BackupFileView{}, nil
		}
		return nil, err
	}
	views := make([]*database.BackupFileView, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			// 单个条目 stat 失败跳过（不阻断整表），debug 留痕避免「备份凭空消失」无从排查
			logger.Debug(`备份文件信息读取失败，已跳过`, zap.String(`file`, filepath.Join(dir, e.Name())), zap.Error(err))
			continue
		}
		views = append(views, &database.BackupFileView{
			FileName:  e.Name(),
			FileDir:   dir,
			CreatedAt: info.ModTime().Format(`2006-01-02 15:04:05`),
			Size:      info.Size(),
		})
	}
	return views, nil
}

// Delete 删除备份文件（实例名与文件名均过白名单，防路径穿越）。
func (b *BackupService) Delete(dbType, instance, fileName string) error {
	if !safeName(instance) || !safeName(fileName) {
		return ErrInvalidInput
	}
	path := filepath.Join(instanceDir(dbType, instance), fileName)
	if err := os.Remove(path); err != nil {
		return err
	}
	return nil
}
