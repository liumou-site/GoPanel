package bastion

import (
	"errors"
	"testing"

	bastiondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/bastion"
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
	if in.Name != "node1" || in.Host != "10.0.0.1" || in.Username != "root" {
		t.Fatalf("首尾空白未清理: %+v", in)
	}
	if in.AuthType != "password" {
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
	if m.Password == "pw" {
		t.Fatal("落库密码不应为明文")
	}
	got, err := DecryptCredential(m.Password)
	if err != nil || got != "pw" {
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
	if m.Password != stored {
		t.Fatal("编辑留空密码应沿用旧密文（不重复加密）")
	}
	if m.Status != "online" || m.LastError != "e" {
		t.Fatal("编辑应保留状态字段")
	}
	got, err := DecryptCredential(m.PrivateKey)
	if err != nil || got != "new-key" {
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
	if m.Password != `` || m.PrivateKey != `` || m.Passphrase != `` {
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
	if m.Password != `` {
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
	if cred.Username != "root" || cred.Password != "pw" || cred.Host != "10.0.0.4" || cred.Port != 2222 {
		t.Fatalf("凭据字段错误: %+v", cred)
	}
	// 请求中覆盖用户名
	cred, err = connectCredentialFromRequest(m, &bastiondata.ConnectRequest{Username: "deploy", Password: "pw"})
	if err != nil || cred.Username != "deploy" {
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
	if format != ImportFormatSSHConfig {
		t.Fatalf("应识别为 ssh_config，实际 %v", format)
	}
	if len(hosts) != 2 {
		t.Fatalf("应解析出 2 台主机，实际 %d", len(hosts))
	}
	first := hosts[0]
	if first.Name != "web-01" || first.Host != "10.0.0.5" || first.Port != 2222 || first.Username != "deploy" {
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
	if format != ImportFormatInventory {
		t.Fatalf("应识别为 inventory，实际 %v", format)
	}
	if len(hosts) != 2 {
		t.Fatalf("应解析出 2 台主机，实际 %d", len(hosts))
	}
	if hosts[0].Host != "10.0.1.1" || hosts[0].Port != 2200 || hosts[0].Username != "root" || hosts[0].Name != "web" {
		t.Fatalf("inventory 首行解析错误（字段：地址[:端口] [用户] [名称] [分组]）: %+v", hosts[0])
	}
	if hosts[1].Name != "db" {
		t.Fatalf("第 3 列为名称应解析为 db: %+v", hosts[1])
	}
}
