// snapshot.go SQLite 整库快照与恢复（导入导出「全量」档的底层能力）。
//
// 为什么放在 store 层：库文件路径与在用连接都归它管，业务层不该关心
// 「当前库是 sqlite 还是 mysql」——那属于连接层的知识。
//
// 为什么用 VACUUM INTO 而不是复制文件：库开着 WAL 时，热复制出来的 db 文件
// 可能缺最新事务、或带上半截 WAL，恢复后就是「数据悄悄丢了」。VACUUM INTO
// 在数据库自身的一致性视图上落盘，得到一个完整可用的库文件。
package store

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// ErrUnsupportedSnapshot 当前数据库不支持整库快照（仅文件型 SQLite 支持）。
var ErrUnsupportedSnapshot = fmt.Errorf(`当前数据库类型不支持整库快照（仅 SQLite 支持）`)

// beforeRestoreSuffix 导入前备份的后缀：覆盖前的库原样留一份，随时可回滚。
const beforeRestoreSuffix = `.before-restore`

// SnapshotSQLite 把默认连接的库导出为一致性快照文件，返回快照绝对路径。
//
// 快照落在库文件同目录：恢复时是同一文件系统上的操作，不会退化成跨设备复制。
func SnapshotSQLite() (string, error) {
	dbx, err := GetDB()
	if err != nil {
		return ``, err
	}
	path, err := sqliteFilePath(dbx)
	if err != nil {
		return ``, err
	}
	out := fmt.Sprintf(`%s.snapshot-%d`, path, time.Now().UnixNano())
	sqlDB, err := dbx.DB()
	if err != nil {
		return ``, err
	}
	// 目标路径不能走占位符（VACUUM INTO 收的是字面量），只能内联；
	// 路径来自本进程配置，仍按不可信处理，转义单引号。
	stmt := fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(out, `'`, `''`)) // #nosec G201 -- VACUUM INTO 只收字面量路径，值来自本进程配置且单引号已转义
	if _, err := sqlDB.Exec(stmt); err != nil {
		_ = os.Remove(out)
		return ``, fmt.Errorf(`导出数据库快照失败: %v`, err)
	}
	return out, nil
}

// BackupBeforeRestore 覆盖前先把当前库落一份 .before-restore 备份，返回备份路径。
// 导入流程先调它，再调 ReplaceSQLite；备份让「导错了」能原地退回。
func BackupBeforeRestore() (string, error) {
	dbx, err := GetDB()
	if err != nil {
		return ``, err
	}
	path, err := sqliteFilePath(dbx)
	if err != nil {
		return ``, err
	}
	snapshot, err := SnapshotSQLite()
	if err != nil {
		return ``, err
	}
	backup := path + beforeRestoreSuffix
	if err := os.Rename(snapshot, backup); err != nil {
		_ = os.Remove(snapshot)
		return ``, fmt.Errorf(`生成导入前备份失败: %v`, err)
	}
	return backup, nil
}

// ReplaceSQLite 用快照文件覆盖库文件内容。调用方必须保证此刻没有写入，
// 且随后重启面板（当前连接认的是旧文件，换内容不等于换连接）。
func ReplaceSQLite(snapshot string) error {
	dbx, err := GetDB()
	if err != nil {
		return err
	}
	path, err := sqliteFilePath(dbx)
	if err != nil {
		return err
	}
	src, err := os.Open(snapshot) // #nosec G304 -- 快照路径由导入流程生成，不是用户直传
	if err != nil {
		return fmt.Errorf(`打开数据库快照失败: %v`, err)
	}
	defer func() { _ = src.Close() }()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf(`创建库文件目录失败: %v`, err)
	}
	// 就地覆盖：库文件可能被挂载点 / 硬链接指向，换文件会让权限与挂载一起变
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G304 -- path 为本进程配置的 SQLite 库文件路径，用户不可指定
	if err != nil {
		return fmt.Errorf(`打开库文件失败: %v`, err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return fmt.Errorf(`写入库文件失败: %v`, err)
	}
	if err := dst.Close(); err != nil {
		return fmt.Errorf(`写入库文件失败: %v`, err)
	}
	// 旧库的 WAL / SHM 必须清掉：留着会让下次启动读到已失效的日志
	for _, suffix := range []string{`-wal`, `-shm`} {
		_ = os.Remove(path + suffix)
	}
	return nil
}

// SnapshotSupported 确认当前连接的库支持整库快照（决定「全量」档是否可用）。
func SnapshotSupported() error {
	dbx, err := GetDB()
	if err != nil {
		return err
	}
	_, err = sqliteFilePath(dbx)
	return err
}

// ConfigFilePath 面板配置文件路径（相对工作目录），全量导入导出随包带走。
func ConfigFilePath() string { return config.DefaultConfigFile }

// sqliteFilePath 取当前 SQLite 库文件绝对路径；非 SQLite 或内存库报错。
func sqliteFilePath(dbx *gorm.DB) (string, error) {
	// 按驱动判断而不是读配置：配置可能被环境变量覆盖过，驱动名才是事实
	if strings.Compare(dbx.Name(), `sqlite`) != 0 {
		return ``, ErrUnsupportedSnapshot
	}
	rows, err := dbx.Raw(`PRAGMA database_list`).Rows()
	if err != nil {
		return ``, fmt.Errorf(`读取 SQLite 库文件路径失败: %v`, err)
	}
	defer func() { _ = rows.Close() }()
	var name string
	for rows.Next() {
		var seq int
		var main, file string
		if err := rows.Scan(&seq, &main, &file); err != nil {
			return ``, fmt.Errorf(`读取 SQLite 库文件路径失败: %v`, err)
		}
		if strings.Compare(main, `main`) == 0 {
			name = file
		}
	}
	if err := rows.Err(); err != nil {
		return ``, fmt.Errorf(`读取 SQLite 库文件路径失败: %v`, err)
	}
	if strings.Compare(name, ``) == 0 || strings.Compare(name, `:memory:`) == 0 {
		return ``, fmt.Errorf(`内存数据库不支持快照`)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return ``, fmt.Errorf(`解析库文件路径失败: %v`, err)
	}
	return abs, nil
}
