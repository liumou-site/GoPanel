package database

// terminal_test.go 终端票据与客户端凭据组装（密码不经 argv 的约定在此固化）。

import (
	"strings"
	"testing"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

func TestTerminalTicketSingleUse(t *testing.T) {
	params := &terminalParams{Uuid: `u1`, Type: database.TypeMySQL, Name: `mysql-1`}
	token, expires, err := IssueTerminalTicket(params)
	if err != nil {
		t.Fatalf("签发票据失败: %v", err)
	}
	if strings.Compare(token, ``) == 0 || expires <= 0 {
		t.Fatalf("票据与过期时间都应有效，实际 %q %d", token, expires)
	}
	got, err := ConsumeTerminalTicket(token)
	if err != nil {
		t.Fatalf("首次核销应成功: %v", err)
	}
	if strings.Compare(got.Uuid, `u1`) != 0 {
		t.Fatalf("核销结果应带回票据参数，实际 %+v", got)
	}
	if _, err := ConsumeTerminalTicket(token); err == nil {
		t.Fatal("票据应单次有效，二次核销必须失败")
	}
}

func TestTerminalTicketRejectsEmpty(t *testing.T) {
	if _, err := ConsumeTerminalTicket(`   `); err == nil {
		t.Fatal("空票据必须判为无效")
	}
}

func TestPgPassFileContent(t *testing.T) {
	f := pgPassFile(pgConn{host: `10.0.0.1`, port: 5432, user: `app`, db: `shop`, pass: `p:a\ss`})
	if f == nil {
		t.Fatal("有密码时应生成密钥文件")
	}
	want := `10.0.0.1:5432:shop:app:p\:a\\ss` + "\n"
	if strings.Compare(f.Content, want) != 0 {
		t.Fatalf("pgpass 内容不符\nwant %q\ngot  %q", want, f.Content)
	}
	if !strings.Contains(f.Path, `pgpass`) {
		t.Fatalf("密钥文件路径应可辨识，实际 %s", f.Path)
	}
	if pp := pgPassFile(pgConn{host: `h`, port: 5432, user: `u`, db: `d`}); pp != nil {
		t.Fatal("免密实例不应落盘 pgpass")
	}
}

func TestHostCliNoPasswordInArgv(t *testing.T) {
	item := &database.Database{
		Type: database.TypeMySQL, Address: `10.0.0.1`, Port: 3306,
		Username: `root`, InitialDB: `app`,
	}
	p := &terminalParams{Type: database.TypeMySQL}
	applyHostCli(p, item, database.TypeMySQL, `secret`)
	if strings.Compare(p.CliPath, ``) == 0 {
		t.Skip("本机未安装 mysql 客户端，跳过参数组装断言")
	}
	for _, a := range p.CliArgs {
		if strings.Compare(a, `secret`) == 0 {
			t.Fatal("密码不得出现在客户端 argv（ps 可见）")
		}
	}
	if len(p.CliEnv) != 1 || strings.Compare(p.CliEnv[0], `MYSQL_PWD=secret`) != 0 {
		t.Fatalf("MySQL 密码应经 MYSQL_PWD 传递，实际 %v", p.CliEnv)
	}
}

func TestMongoRCFileEscapes(t *testing.T) {
	f := mongoRCFile(`root`, `p'a"s\s`, `admin`)
	if f == nil {
		t.Fatal("应有 mongosh 启动脚本")
	}
	if strings.Contains(f.Content, `p'a"s\s`) {
		t.Fatalf("密码应转义后写入，实际 %q", f.Content)
	}
	if !strings.Contains(f.Content, `db.getSiblingDB("admin").auth(`) {
		t.Fatalf("启动脚本应完成认证，实际 %q", f.Content)
	}
}
