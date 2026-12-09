// host.go 主机入参规范化、模型构建与凭据加解密。
package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// normalizeInput 清洗入参文本（去首尾空白，认证方式小写）
func normalizeInput(in *HostInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.Username = strings.TrimSpace(in.Username)
	in.GroupUuid = strings.TrimSpace(in.GroupUuid)
	in.Remark = strings.TrimSpace(in.Remark)
	in.AuthType = strings.ToLower(strings.TrimSpace(in.AuthType))
	if in.Port == 0 {
		in.Port = 22
	}
}

// buildModel 由入参构建数据模型。
//
//   - old 为 nil 表示新增；
//   - 编辑时若凭据字段留空，则回填 old 中的密文（实现「不改凭据即可保存其他字段」）；
//   - 凭据非空时统一加密后再落库，保证库中无明文；
//   - RememberCredential 为 false 时强制清空全部凭据，保证「不记住」的主机
//     库里不存在任何密码 / 私钥。
func buildModel(in *HostInput, old *bastiondata.Host) (*bastiondata.Host, error) {
	// 凭据策略：新增 nil 视为 true；编辑 nil 沿用原设置
	remember := in.rememberCredential()
	if in.RememberCredential == nil && old != nil {
		remember = old.IsRememberCredential()
	}
	m := &bastiondata.Host{
		Name:               in.Name,
		Host:               in.Host,
		Port:               in.Port,
		Username:           in.Username,
		AuthType:           in.AuthType,
		RememberCredential: &remember,
		GroupUuid:          in.GroupUuid,
		Remark:             in.Remark,
	}
	if !remember {
		// 连接时手动输入：不托管任何凭据；保留原状态字段（Save 为全字段更新）
		if old != nil {
			m.Status = old.Status
			m.LastCheckAt = old.LastCheckAt
			m.LastError = old.LastError
		}
		return m, nil
	}
	// 凭据：新增时直接用入参；编辑时空值则沿用旧密文
	password := in.Password
	privateKey := in.PrivateKey
	passphrase := in.Passphrase
	if old != nil {
		if strings.Compare(password, ``) == 0 {
			password = old.Password
		}
		if strings.Compare(privateKey, ``) == 0 {
			privateKey = old.PrivateKey
		}
		if strings.Compare(passphrase, ``) == 0 {
			passphrase = old.Passphrase
		}
		m.Status = old.Status
		m.LastCheckAt = old.LastCheckAt
		m.LastError = old.LastError
	}
	// 新增或凭据被修改时才加密（沿用旧值时不重复加密，避免双重加密）
	encPassword, err := encryptOrKeep(password, old, func(o *bastiondata.Host) string { return o.Password })
	if err != nil {
		return nil, err
	}
	encKey, err := encryptOrKeep(privateKey, old, func(o *bastiondata.Host) string { return o.PrivateKey })
	if err != nil {
		return nil, err
	}
	encPass, err := encryptOrKeep(passphrase, old, func(o *bastiondata.Host) string { return o.Passphrase })
	if err != nil {
		return nil, err
	}
	m.Password = encPassword
	m.PrivateKey = encKey
	m.Passphrase = encPass
	return m, nil
}

// encryptOrKeep 值未变化（等于旧密文）时保持原样，否则加密
func encryptOrKeep(value string, old *bastiondata.Host, pick func(*bastiondata.Host) string) (string, error) {
	if strings.Compare(value, ``) == 0 {
		return ``, nil
	}
	if old != nil && strings.Compare(value, pick(old)) == 0 {
		return value, nil // 已加密的旧值，原样保留
	}
	return EncryptCredential(value)
}

// DecryptHostCredentials 将数据模型中的密文凭据解密为拨号所需结构
func DecryptHostCredentials(m *bastiondata.Host) (*Credentials, error) {
	password, err := DecryptCredential(m.Password)
	if err != nil {
		return nil, err
	}
	privateKey, err := DecryptCredential(m.PrivateKey)
	if err != nil {
		return nil, err
	}
	passphrase, err := DecryptCredential(m.Passphrase)
	if err != nil {
		return nil, err
	}
	return &Credentials{
		AuthType:   m.AuthType,
		Username:   m.Username,
		Password:   password,
		PrivateKey: privateKey,
		Passphrase: passphrase,
		Host:       m.Host,
		Port:       m.Port,
	}, nil
}
