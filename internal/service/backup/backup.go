// Package backup 统一备份中心。
//
// 三类目标（应用 / 数据库 / 目录）共用同一套：备份账号（LOCAL / S3 兼容）、
// 备份记录（backup_record）、定时计划（backup_plan）与恢复编排。
// 目标差异只在「采集与还原」环节（app_backup.go / db_backup.go / dir_backup.go）。
//
// 目录布局（相对工作目录 data/backup/）：
//
//	app/<ident>/<file>.tar.gz      应用备份包
//	database/<instance>/<file>.tar.gz  数据库备份包
//	directory/<hash>/<file>.tar.gz 目录备份包
//	tmp/                           打包 / 恢复临时区（用后即删）
//	download/                      远端备份下载缓存
package backup

import (
	"errors"
	"path/filepath"
	"strings"

	backupaccountrepo "cnb.cool/liumou178/GoPanel/internal/repository/backupaccount"
	backupplanrepo "cnb.cool/liumou178/GoPanel/internal/repository/backupplan"
	backuprecordrepo "cnb.cool/liumou178/GoPanel/internal/repository/backuprecord"
)

// Service 备份中心服务。
type Service struct {
	accounts *backupaccountrepo.Repo
	records  *backuprecordrepo.Repo
	plans    *backupplanrepo.Repo
}

// Svc 全局服务单例（路由与调度器共用）
var Svc = New()

// New 创建服务
func New() *Service {
	return &Service{
		accounts: backupaccountrepo.New(),
		records:  backuprecordrepo.New(),
		plans:    backupplanrepo.New(),
	}
}

// 领域错误（在通用 berrors 之上的备份特有语义）
var (
	// ErrLocalBuiltin 内置本地账号不可删除
	ErrLocalBuiltin = errors.New(`内置本地账号不可删除`)
	// ErrAccountNameExists 账号名已存在
	ErrAccountNameExists = errors.New(`备份账号名已存在`)
	// ErrLocalCreateForbidden 不允许新增本地账号（本地账号由系统内置）
	ErrLocalCreateForbidden = errors.New(`本地备份账号由系统内置，无需手动添加`)
	// ErrPathNotAllowed 目标路径不在允许范围内
	ErrPathNotAllowed = errors.New(`目标路径不在允许范围内`)
	// ErrManifestInvalid 备份包元数据缺失或不匹配
	ErrManifestInvalid = errors.New(`备份包元数据缺失或与目标不匹配`)
	// ErrRecordNotSuccess 备份记录尚未成功完成
	ErrRecordNotSuccess = errors.New(`备份记录尚未成功完成，无法执行该操作`)
	// ErrTargetRunning 同一目标已有执行中的备份 / 恢复
	ErrTargetRunning = errors.New(`同一目标已有执行中的备份或恢复`)
	// ErrSpecInvalid cron 表达式不合法
	ErrSpecInvalid = errors.New(`cron 表达式不合法（5 段：分 时 日 月 周）`)
)

// backupRoot 备份根目录。
func backupRoot() string { return filepath.Join(`data`, `backup`) }

// backupTmpDir 临时工作区。
func backupTmpDir() string { return filepath.Join(backupRoot(), `tmp`) }

// backupDownloadDir 远端备份下载缓存目录。
func backupDownloadDir() string { return filepath.Join(backupRoot(), `download`) }

// targetBackupDir 目标的备份目录（相对 data/backup）。
func targetBackupDir(targetType, targetName string) string {
	return filepath.Join(targetType, safeDirName(targetName))
}

// safeDirName 把目标名折叠为安全的目录段（目录备份的 targetName 可能含路径分隔符）。
func safeDirName(name string) string {
	replaced := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', ' ', '\t':
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if strings.Compare(replaced, ``) == 0 {
		return `unnamed`
	}
	return replaced
}
