// recover.go 备份恢复。
//
// 安全约定（与 backup.go 一致）：
//   - 目标库名 / 实例名 / 备份文件名一律先过 safeName 白名单校验；
//   - 本地容器恢复经 execInContainerStdin 以 argv 直传 + stdin 喂解压内容：
//     无临时文件落盘、不经 sh -c（无 shell 注入面）；
//   - 密码经环境变量（MYSQL_PWD / PGPASSWORD）或临时配置文件（MongoDB URI）传递。
package database

import (
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// Recover 从备份文件恢复。
func (b *BackupService) Recover(req *database.BackupRecover) error {
	item, err := b.svc.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	typ := database.NormalizeType(item.Type)
	if !safeName(item.Name) || !safeName(req.FileName) {
		return ErrInvalidInput
	}
	// req.Name 为目标库名：空 / `*` 由各类型分支按业务规则拒绝或处理
	if strings.Compare(req.Name, ``) != 0 && strings.Compare(req.Name, `*`) != 0 && !safeName(req.Name) {
		return ErrInvalidInput
	}
	backupFile := filepath.Join(instanceDir(typ, item.Name), req.FileName)
	if _, err := os.Stat(backupFile); err != nil {
		return fmt.Errorf(`备份文件不存在: %s`, req.FileName)
	}
	switch typ {
	case database.TypeMySQL:
		return b.recoverMysql(item, req.Name, backupFile)
	case database.TypePostgresql:
		return b.recoverPg(item, req.Name, backupFile)
	case database.TypeRedis:
		return b.recoverRedis(item, backupFile)
	case database.TypeMongodb:
		return b.recoverMongo(item, req.Name, backupFile)
	default:
		return ErrUnsupportedType
	}
}

// recoverMysql MySQL 恢复。
func (b *BackupService) recoverMysql(item *database.Database, dbName, file string) error {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return err
	}
	// 整库备份需要落到具体库
	target := dbName
	if strings.Compare(target, ``) == 0 || strings.Compare(target, `*`) == 0 {
		return fmt.Errorf(`MySQL 恢复需要指定目标库名`)
	}
	if err := b.ensureDB(item, target); err != nil {
		return err
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		stdin, err := openGzipFile(file)
		if err != nil {
			return err
		}
		defer func() { _ = stdin.Close() }()
		out, code, err := execInContainerStdin(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint,
			Cmd: []string{`mysql`, `-uroot`, target}, Env: []string{`MYSQL_PWD=` + pass}, Stdin: stdin})
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf(`恢复失败（容器内 mysql 退出码 %d）：%s`, code, trimOutput([]byte(out)))
		}
		return nil
	}
	// 密码经 MYSQL_PWD 环境变量传递（不进 argv）；备份文件在进程内解压后喂 stdin
	args := mysqlConnArgs(item.Address, item.Port, item.Username)
	if strings.Compare(target, ``) != 0 {
		args = append(args, target)
	}
	return gunzipCommandInput(file, `mysql`, args, []string{`MYSQL_PWD=` + pass})
}

// ensureDB 目标库不存在时先建（恢复前置；库名标识符经 mysqlIdent 转义）。
func (b *BackupService) ensureDB(item *database.Database, dbName string) error {
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if _, err := b.svc.mysql.GetByInstance(item.Uuid, dbName); err != nil {
		_ = executor.CreateDatabase(dbName, `utf8mb4`, `utf8mb4_general_ci`)
	}
	return nil
}

// recoverPg PostgreSQL 恢复。
func (b *BackupService) recoverPg(item *database.Database, dbName, file string) error {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return err
	}
	target := dbName
	if strings.Compare(target, ``) == 0 || strings.Compare(target, `*`) == 0 {
		return fmt.Errorf(`PostgreSQL 恢复需要指定目标库名`)
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		stdin, err := openGzipFile(file)
		if err != nil {
			return err
		}
		defer func() { _ = stdin.Close() }()
		out, code, err := execInContainerStdin(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint,
			Cmd: []string{`psql`, `-U`, `postgres`, `-d`, target}, Env: []string{`PGPASSWORD=` + pass}, Stdin: stdin})
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf(`恢复失败（容器内 psql 退出码 %d）：%s`, code, trimOutput([]byte(out)))
		}
		return nil
	}
	// 密码经 PGPASSWORD 环境变量传递；备份文件在进程内解压后喂 stdin
	args := []string{`-h`, item.Address, `-p`, fmt.Sprintf(`%d`, item.Port), `-U`, item.Username, `-d`, target}
	return gunzipCommandInput(file, `psql`, args, []string{`PGPASSWORD=` + pass})
}

// recoverRedis Redis 恢复（覆盖 RDB 文件，需容器内重启 Redis 生效）。
func (b *BackupService) recoverRedis(item *database.Database, file string) error {
	if strings.Compare(item.From, database.FromLocal) != 0 {
		return fmt.Errorf(`远程 Redis 恢复暂不支持，请在本机容器实例上操作`)
	}
	// #nosec G304 -- 路径为面板数据库备份目录内的备份文件
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return err
	}
	conf, err := executor.Config(`dir`, `dbfilename`)
	if err != nil {
		return err
	}
	rdbPath := filepath.Join(conf[`dir`], conf[`dbfilename`])
	if err := copyToContainer(item.Address, item.EngineEndpoint, rdbPath, data); err != nil {
		return err
	}
	return fmt.Errorf(`RDB 已写入 %s，请在容器内执行重启（如 redis-server 重载）后生效`, rdbPath)
}

// recoverMongo MongoDB 恢复（mongorestore 归档导入）。
// 密码经临时配置文件（--config）传入，不进 argv；归档经 stdin 喂入（--archive）。
func (b *BackupService) recoverMongo(item *database.Database, dbName, file string) error {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return err
	}
	host := item.Address
	if strings.Compare(item.From, database.FromLocal) == 0 {
		host = `127.0.0.1`
	}
	args := []string{`mongorestore`, `--archive`, `--gzip`}
	if strings.Compare(dbName, ``) != 0 && strings.Compare(dbName, `*`) != 0 {
		args = append(args, `--db`, dbName, `--drop`)
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		// 配置文件随 tar 复制进容器（0600），用完即删
		const cfgPath = `/tmp/gopanel_mongo_cfg.json`
		if err := copyToContainer(item.Address, item.EngineEndpoint, cfgPath, mongoConfigData(item.Username, pass, host, item.Port)); err != nil {
			return err
		}
		defer removeInContainer(item.Address, item.EngineEndpoint, cfgPath)
		args = append(args, `--config`, cfgPath)
		stdin, err := openGzipFile(file)
		if err != nil {
			return err
		}
		defer func() { _ = stdin.Close() }()
		out, code, err := execInContainerStdin(context.Background(), &execParams{Container: item.Address, Endpoint: item.EngineEndpoint, Cmd: args, Stdin: stdin})
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf(`恢复失败: %s`, strings.TrimSpace(out))
		}
		return nil
	}
	cfgFile, err := writeMongoConfigFile(item.Username, pass, host, item.Port)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(cfgFile) }()
	args = append(args, `--config`, cfgFile)
	stdin, err := openGzipFile(file)
	if err != nil {
		return err
	}
	defer func() { _ = stdin.Close() }()
	cmd := exec.Command(`mongorestore`, args[1:]...)
	cmd.Stdin = stdin
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf(`mongorestore 执行失败: %w（%s）`, err, trimOutput(out))
	}
	return nil
}

// gzipFile gzip 解压流 + 底层文件句柄（Close 时一并关闭）。
type gzipFile struct {
	*gzip.Reader          // 内嵌 gzip 解压流
	raw          *os.File // 底层备份文件句柄
}

// Close 关闭解压流与底层文件。
func (g *gzipFile) Close() error {
	rerr := g.Reader.Close()
	ferr := g.raw.Close()
	if rerr != nil {
		return rerr
	}
	return ferr
}

// openGzipFile 打开 gzip 备份文件并返回解压流（调用方负责 Close）。
func openGzipFile(file string) (*gzipFile, error) {
	// #nosec G304 -- 路径为面板数据库备份目录内的 gzip 备份文件
	raw, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(raw)
	if err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf(`读取备份文件失败（非 gzip 格式）: %w`, err)
	}
	return &gzipFile{Reader: gz, raw: raw}, nil
}
