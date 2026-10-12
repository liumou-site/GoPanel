// export_entry.go 单台主机的导出渲染（ssh_config 块 / 逐行清单）。
//
// 导出过程中即可完成凭据解密的降级处理：凭据解密失败不阻断整份导出，
// 而是跳过该条并把原因收集为告警，避免一台坏数据导致全部导出失败。
package bastion

import (
	"strconv"
	"strings"

	bastiondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/bastion"
)

// exportEntry 单台主机的导出素材（凭据仅在勾选时填充）
type exportEntry struct {
	Name       string   // 主机显示名称
	Host       string   // 主机地址
	Port       int      // SSH 端口
	Username   string   // 登录用户名
	AuthType   string   // 认证方式 password / key
	Group      string   // 所属分组
	Remark     string   // 备注
	Password   string   // 导出的明文密码（仅勾选时填充）
	PrivateKey string   // 导出的明文私钥（仅勾选时填充）
	Passphrase string   // 导出的明文私钥口令（仅勾选时填充）
	Warnings   []string // 该主机导出过程中的逐条告警

	// privateKeyPath ssh_config 中 IdentityFile 指向的路径（私钥单独成文件）
	privateKeyPath string
}

// newExportEntry 由数据模型构建导出素材，按选项解密所需凭据
func newExportEntry(row *bastiondata.Host, opts *ExportOptions) *exportEntry {
	groupName, _ := groupNameByUuid(row.GroupUuid)
	entry := &exportEntry{
		Name:     exportDisplayName(row),
		Host:     strings.TrimSpace(row.Host),
		Port:     row.Port,
		Username: strings.TrimSpace(row.Username),
		AuthType: row.AuthType,
		Group:    groupName,
		Remark:   strings.TrimSpace(row.Remark),
	}
	if opts.CredentialFree() {
		return entry
	}
	entry.loadCredentials(row, opts)
	return entry
}

// loadCredentials 按勾选解密凭据；解密失败时降级为「不导出凭据」并给出告警
func (e *exportEntry) loadCredentials(row *bastiondata.Host, opts *ExportOptions) {
	if opts.IncludePassword && row.Password != `` {
		pwd, err := DecryptCredential(row.Password)
		if err != nil {
			e.Warnings = append(e.Warnings, e.Name+`：密码解密失败，已跳过导出该条凭据`)
		} else {
			e.Password = pwd
		}
	}
	if opts.IncludePrivateKey && row.PrivateKey != `` {
		key, err := DecryptCredential(row.PrivateKey)
		if err != nil {
			e.Warnings = append(e.Warnings, e.Name+`：私钥解密失败，已跳过导出该条凭据`)
		} else {
			e.PrivateKey = key
		}
	}
	if opts.IncludePassphrase && row.Passphrase != `` {
		pass, err := DecryptCredential(row.Passphrase)
		if err != nil {
			e.Warnings = append(e.Warnings, e.Name+`：私钥口令解密失败，已跳过导出该条凭据`)
		} else {
			e.Passphrase = pass
		}
	}
	if e.Password == `` && e.PrivateKey == `` {
		e.Warnings = append(e.Warnings, e.Name+`：面板中未保存凭据，导出内容不含登录凭据`)
	}
}

// WriteSSHConfig 写出该主机的 ssh_config 块（导出文件由多块拼成）
func (e *exportEntry) WriteSSHConfig(buf *strings.Builder) { e.writeSSHConfig(buf) }

// writeSSHConfig 写出一个 Host 块
func (e *exportEntry) writeSSHConfig(buf *strings.Builder) {
	buf.WriteString(`Host ` + e.Name + "\n")
	buf.WriteString(`    HostName ` + e.Host + "\n")
	if e.Port > 0 {
		buf.WriteString(`    Port ` + strconv.Itoa(e.Port) + "\n")
	}
	if e.Username != `` {
		buf.WriteString(`    User ` + e.Username + "\n")
	}
	if e.Password != `` {
		// ssh 命令行客户端无密码字段，此处写注释，供 sshpass 等工具或人工转换使用
		buf.WriteString(`    # Password ` + e.Password + "\n")
	}
	if e.privateKeyPath != `` {
		// 私钥单独成文件，配置块内仅写路径，保持 ssh_config 合法
		buf.WriteString(`    IdentityFile ` + e.privateKeyPath + "\n")
	}
	if e.Passphrase != `` {
		// 私钥口令同样不是 ssh_config 字段，写注释提示人工确认
		buf.WriteString(`    # Passphrase ` + e.Passphrase + "\n")
	}
	if e.Group != `` {
		buf.WriteString(`    # Group ` + e.Group + "\n")
	}
	if e.Remark != `` {
		buf.WriteString(`    # Remark ` + e.Remark + "\n")
	}
}

// inventoryLine 写出一行逐行清单：地址[:端口] 用户 名称 分组 备注
//
// 备注可能含空格，因此放在最后并原样输出（再次导入时会被合并为一个字段）。
func (e *exportEntry) inventoryLine() string {
	fields := []string{exportAddressByHost(e.Host, e.Port)}
	if e.Username != `` {
		fields = append(fields, e.Username)
	}
	if e.Name != `` && e.Name != e.Host {
		fields = append(fields, e.Name)
	}
	if e.Group != `` {
		fields = append(fields, e.Group)
	}
	if e.Remark != `` {
		fields = append(fields, e.Remark)
	}
	return strings.Join(fields, ` `)
}

// exportAddress 拼出导出用地址（导出地址需要把 name 排除在外，单独实现）
func exportAddress(row *bastiondata.Host) string {
	host := strings.TrimSpace(row.Host)
	if strings.Contains(host, `:`) && !strings.HasPrefix(host, `[`) {
		host = `[` + host + `]`
	}
	if row.Port > 0 && row.Port != importDefaultPort {
		return host + `:` + strconv.Itoa(row.Port)
	}
	return host
}

// exportDisplayName 导出用的主机名称（缺省回退地址）
func exportDisplayName(row *bastiondata.Host) string {
	if name := strings.TrimSpace(row.Name); name != `` {
		return name
	}
	return strings.TrimSpace(row.Host)
}

// exportAddressByHost 由地址与端口拼接导出用地址
func exportAddressByHost(host string, port int) string {
	row := &bastiondata.Host{Host: host, Port: port}
	return exportAddress(row)
}

// exportKeyFileName 依据主机名给出私钥文件的建议名称
func exportKeyFileName(name string) string {
	key := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '/', '\\', ':':
			return '_'
		}
		return r
	}, name)
	if key == `` {
		key = `id_ed25519`
	}
	return `id_` + key
}

// InventoryLine 写出该主机的逐行清单
func (e *exportEntry) InventoryLine() string { return e.inventoryLine() }
