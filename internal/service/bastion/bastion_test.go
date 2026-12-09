package bastion

import (
	"errors"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// 主机入参规范化与凭据加密落库（不含网络）。

func TestNormalizeInput(t *testing.T) {
	in := &HostInput{
		Name:      "  node1 ",
		Host:      " 10.0.0.1 ",
		Username:  " root ",
		GroupUuid: " web ",
		Remark:    " 备注 ",
		AuthType:  " PASSWORD ",
	}
	normalizeInput(in)
	if strings.Compare(in.Name, "node1") != 0 || strings.Compare(in.Host, "10.0.0.1") != 0 || strings.Compare(in.Username, "root") != 0 {
		t.Fatalf("首尾空白未清理: %+v", in)
	}
	if strings.Compare(in.AuthType, "password") != 0 {
		t.Fatalf("认证方式应小写: %q", in.AuthType)
	}
	if in.Port != 22 {
		t.Fatalf("默认端口应为 22，实际 %d", in.Port)
	}
}

func TestBuildModelNewEncrypts(t *testing.T) {
	in := &HostInput{Name: "n1", Host: "10.0.0.2", Port: 2222, Username: "u", AuthType: "password", Password: "pw"}
	m, err := buildModel(in, nil)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if strings.Compare(m.Password, "pw") == 0 {
		t.Fatal("落库密码不应为明文")
	}
	got, err := DecryptCredential(m.Password)
	if err != nil || strings.Compare(got, "pw") != 0 {
		t.Fatalf("密码应可解密回原值: %q %v", got, err)
	}
	if m.Port != 2222 {
		t.Fatalf("端口应保留 2222，实际 %d", m.Port)
	}
}

func TestBuildModelEditKeepsBlankCredential(t *testing.T) {
	stored, _ := EncryptCredential("old-pw")
	old := &bastiondata.Host{Password: stored, Status: "online", LastError: "e"}
	in := &HostInput{Name: "n1", Host: "10.0.0.2", AuthType: "key", PrivateKey: "new-key"}
	m, err := buildModel(in, old)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if strings.Compare(m.Password, stored) != 0 {
		t.Fatal("编辑留空密码应沿用旧密文（不重复加密）")
	}
	if strings.Compare(m.Status, "online") != 0 || strings.Compare(m.LastError, "e") != 0 {
		t.Fatal("编辑应保留状态字段")
	}
	got, err := DecryptCredential(m.PrivateKey)
	if err != nil || strings.Compare(got, "new-key") != 0 {
		t.Fatalf("新私钥应加密落库: %q %v", got, err)
	}
}

func TestBuildModelNotRememberDropsCredentials(t *testing.T) {
	remember := false
	in := &HostInput{
		Name: "n1", Host: "10.0.0.3", Port: 22, Username: "u",
		AuthType: "password", Password: "pw", RememberCredential: &remember,
	}
	m, err := buildModel(in, nil)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if m.IsRememberCredential() {
		t.Fatal("应标记为不记住凭据")
	}
	if strings.Compare(m.Password, ``) != 0 || strings.Compare(m.PrivateKey, ``) != 0 || strings.Compare(m.Passphrase, ``) != 0 {
		t.Fatalf("不记住凭据时不应落任何凭据: %+v", m)
	}
}

func TestBuildModelEditNotRememberClearsOldCredentials(t *testing.T) {
	remember := false
	stored, _ := EncryptCredential("old-pw")
	old := &bastiondata.Host{Password: stored, RememberCredential: &[]bool{true}[0]}
	in := &HostInput{
		Name: "n1", Host: "10.0.0.3", Username: "u",
		AuthType: "password", RememberCredential: &remember,
	}
	m, err := buildModel(in, old)
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if strings.Compare(m.Password, ``) != 0 {
		t.Fatal("从「记住」改为「不记住」时应清空旧密文")
	}
}

func TestConnectCredentialFromRequest(t *testing.T) {
	m := &bastiondata.Host{Host: "10.0.0.4", Port: 2222, Username: "root", AuthType: "password"}
	// 缺少凭据
	if _, err := connectCredentialFromRequest(m, &bastiondata.ConnectRequest{}); !errors.Is(err, ErrCredentialMissing) {
		t.Fatalf("缺凭据应返回 ErrCredentialMissing，实际 %v", err)
	}
	// 携带密码，用户名沿用主机配置
	cred, err := connectCredentialFromRequest(m, &bastiondata.ConnectRequest{Password: "pw"})
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if strings.Compare(cred.Username, "root") != 0 || strings.Compare(cred.Password, "pw") != 0 || strings.Compare(cred.Host, "10.0.0.4") != 0 || cred.Port != 2222 {
		t.Fatalf("凭据字段错误: %+v", cred)
	}
	// 请求中覆盖用户名
	cred, err = connectCredentialFromRequest(m, &bastiondata.ConnectRequest{Username: "deploy", Password: "pw"})
	if err != nil || strings.Compare(cred.Username, "deploy") != 0 {
		t.Fatalf("应采用请求中的用户名: %+v %v", cred, err)
	}
}

func TestParseImportContentSSHConfig(t *testing.T) {
	content := `
Host web-01
    HostName 10.0.0.5
    Port 2222
    User deploy
    IdentityFile ~/.ssh/id_ed25519

Host db-01
    HostName 10.0.0.6
    User root
`
	format, hosts, err := ParseImportContent(content, ImportFormatAuto, &ImportOptions{})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(string(format), string(ImportFormatSSHConfig)) != 0 {
		t.Fatalf("应识别为 ssh_config，实际 %v", format)
	}
	if len(hosts) != 2 {
		t.Fatalf("应解析出 2 台主机，实际 %d", len(hosts))
	}
	first := hosts[0]
	if strings.Compare(first.Name, "web-01") != 0 || strings.Compare(first.Host, "10.0.0.5") != 0 || first.Port != 2222 || strings.Compare(first.Username, "deploy") != 0 {
		t.Fatalf("首台主机字段错误: %+v", first)
	}
	if !first.HostNameOk {
		t.Fatalf("ssh_config 中显式 HostName 应标记 HostNameOk")
	}
}

func TestParseImportContentInventory(t *testing.T) {
	content := "10.0.1.1:2200 root web\n10.0.1.2 ansible db"
	format, hosts, err := ParseImportContent(content, ImportFormatAuto, &ImportOptions{})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(string(format), string(ImportFormatInventory)) != 0 {
		t.Fatalf("应识别为 inventory，实际 %v", format)
	}
	if len(hosts) != 2 {
		t.Fatalf("应解析出 2 台主机，实际 %d", len(hosts))
	}
	if strings.Compare(hosts[0].Host, "10.0.1.1") != 0 || hosts[0].Port != 2200 || strings.Compare(hosts[0].Username, "root") != 0 || strings.Compare(hosts[0].Name, "web") != 0 {
		t.Fatalf("inventory 首行解析错误（字段：地址[:端口] [用户] [名称] [分组]）: %+v", hosts[0])
	}
	if strings.Compare(hosts[1].Name, "db") != 0 {
		t.Fatalf("第 3 列为名称应解析为 db: %+v", hosts[1])
	}
}
