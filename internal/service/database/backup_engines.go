// backup_engines.go 各引擎的备份实现（MySQL / PostgreSQL / Redis / MongoDB）。
// 与 backup.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 入口编排（Create / List / Delete）见 backup.go。
//
// 凭据处理与注入面约定同 backup.go：环境变量传密码、容器命令 argv 直传。
package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

func (b *BackupService) backupMysql(item *database.Database, dbName, fileBase string) (string, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return ``, err
	}
	args := []string{`mysqldump`, `--single-transaction`, `--quick`, `--routines`, `--triggers`}
	if strings.Compare(dbName, ``) != 0 && strings.Compare(dbName, `*`) != 0 {
		args = append(args, dbName)
	} else {
		args = append(args, `--all-databases`)
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		// argv 直传容器（不经 sh -c），密码经环境变量；压缩在进程内完成
		out, code, err := execInContainer(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint, Cmd: args, Env: []string{`MYSQL_PWD=` + pass}})
		if err != nil {
			return ``, err
		}
		if code != 0 {
			return ``, fmt.Errorf(`mysqldump 执行失败（容器内退出码 %d）：%s`, code, trimOutput([]byte(out)))
		}
		gz, gerr := gzipBytes([]byte(out))
		if gerr != nil {
			return ``, gerr
		}
		return writeBackupFile(fileBase+`.sql.gz`, gz)
	}
	base := mysqlConnArgs(item.Address, item.Port, item.Username)
	full := append(append([]string{}, base...), args[1:]...)
	// 密码经 MYSQL_PWD 环境变量传递（不进 argv，ps 不可见）；直接 exec，不经 sh -c
	out, err := gzipCommandOutput(`mysqldump`, full, []string{`MYSQL_PWD=` + pass})
	if err != nil {
		return ``, err
	}
	return writeBackupFile(fileBase+`.sql.gz`, out)
}

// backupPg PostgreSQL 备份。
func (b *BackupService) backupPg(item *database.Database, dbName, fileBase string) (string, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return ``, err
	}
	args := []string{`pg_dump`}
	if strings.Compare(dbName, ``) != 0 && strings.Compare(dbName, `*`) != 0 {
		args = append(args, `-d`, dbName)
	} else {
		args = append(args, `--all-databases`)
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		out, code, err := execInContainer(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint, Cmd: args, Env: []string{`PGPASSWORD=` + pass}})
		if err != nil {
			return ``, err
		}
		if code != 0 {
			return ``, fmt.Errorf(`pg_dump 执行失败（容器内退出码 %d）：%s`, code, trimOutput([]byte(out)))
		}
		gz, gerr := gzipBytes([]byte(out))
		if gerr != nil {
			return ``, gerr
		}
		return writeBackupFile(fileBase+`.sql.gz`, gz)
	}
	base := []string{`-h`, item.Address, `-p`, fmt.Sprintf(`%d`, item.Port), `-U`, item.Username}
	full := append(append([]string{}, base...), args[1:]...)
	// 密码经 PGPASSWORD 环境变量传递；直接 exec，不经 sh -c
	out, err := gzipCommandOutput(`pg_dump`, full, []string{`PGPASSWORD=` + pass})
	if err != nil {
		return ``, err
	}
	return writeBackupFile(fileBase+`.sql.gz`, out)
}

// backupRedis Redis 备份（本地容器：SAVE 后复制 dump.rdb）。
func (b *BackupService) backupRedis(item *database.Database, fileBase string) (string, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return ``, err
	}
	if strings.Compare(item.From, database.FromLocal) != 0 {
		return ``, fmt.Errorf(`远程 Redis 备份暂不支持，请在本机容器实例上操作`)
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return ``, err
	}
	if err := executor.SetConfig(`save`, `900 1 300 10 60 10000`); err != nil {
		return ``, err
	}
	// 触发一次 SAVE（忽略持久化规则差异）
	if _, code, err := execInContainer(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint,
		Cmd: []string{`redis-cli`, `--no-auth-warning`, `SAVE`}, Env: []string{`REDISCLI_AUTH=` + pass}}); err != nil || code != 0 {
		return ``, fmt.Errorf(`执行 Redis SAVE 失败: %v`, err)
	}
	conf, err := executor.Config(`dir`, `dbfilename`)
	if err != nil {
		return ``, err
	}
	rdbPath := filepath.Join(conf[`dir`], conf[`dbfilename`])
	out, err := copyFromContainer(item.Address, item.EngineEndpoint, rdbPath)
	if err != nil {
		return ``, err
	}
	return writeBackupFile(fileBase+`.rdb`, out)
}

// backupMongo MongoDB 备份（mongodump 归档）。
// 密码写入临时配置文件（JSON，YAML 子集）后以 --config 传入，不进 argv。
func (b *BackupService) backupMongo(item *database.Database, dbName, fileBase string) (string, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return ``, err
	}
	host := item.Address
	if strings.Compare(item.From, database.FromLocal) == 0 {
		host = `127.0.0.1`
	}
	args := []string{`mongodump`}
	if strings.Compare(dbName, ``) != 0 && strings.Compare(dbName, `*`) != 0 {
		args = append(args, `-d`, dbName)
	}
	args = append(args, `--archive`, `--gzip`)
	if strings.Compare(item.From, database.FromLocal) == 0 {
		// 配置文件随 tar 复制进容器（0600），用完即删
		const cfgPath = `/tmp/gopanel_mongo_cfg.json`
		if err := copyToContainer(item.Address, item.EngineEndpoint, cfgPath, mongoConfigData(item.Username, pass, host, item.Port)); err != nil {
			return ``, err
		}
		defer removeInContainer(item.Address, item.EngineEndpoint, cfgPath)
		args = append(args, `--config`, cfgPath)
		out, code, err := execInContainer(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint, Cmd: args})
		if err != nil {
			return ``, err
		}
		if code != 0 {
			return ``, fmt.Errorf(`mongodump 执行失败（容器内退出码 %d）：%s`, code, trimOutput([]byte(out)))
		}
		return writeBackupFile(fileBase+`.gz`, []byte(out))
	}
	cfgFile, err := writeMongoConfigFile(item.Username, pass, host, item.Port)
	if err != nil {
		return ``, err
	}
	defer func() { _ = os.Remove(cfgFile) }()
	args = append(args, `--config`, cfgFile)
	out, err := exec.Command(`mongodump`, args[1:]...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return ``, fmt.Errorf(`mongodump 执行失败: %w（%s）`, err, trimOutput(exitErr.Stderr))
		}
		return ``, err
	}
	return writeBackupFile(fileBase+`.gz`, out)
}
