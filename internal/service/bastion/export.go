// export.go 主机清单导出：查询受管主机 → 按格式渲染文本文件。
//
// 导出是导入的反向能力：ssh_config 可被 ssh 命令与其他面板直接识别，
// inventory 则是人类可读的逐行清单。两者默认都不含任何凭据；
// 只有用户显式勾选、且（安全码开启时）通过校验，才会写入明文凭据。
// 私钥无法内联进 ssh_config，因此勾选私钥时以「清单 + 私钥文件」打包为 zip 下发。
package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// exportDefaultKeyDir 私钥随包导出时的目录名（包内相对路径）
const exportDefaultKeyDir = `keys`

// Export 按筛选条件导出主机清单，返回文件内容与建议文件名。
func (s *Service) Export(opts *ExportOptions) (*ExportFile, error) {
	if opts == nil {
		opts = &ExportOptions{}
	}
	opts.Normalize()
	if !ValidExportFormat(opts.Format) {
		return nil, ErrInvalidInput
	}
	rows, err := exportRows(opts)
	if err != nil {
		return nil, err
	}
	file := &ExportFile{Format: opts.Format, Total: len(rows)}
	if len(rows) == 0 {
		file.Warnings = append(file.Warnings, `当前筛选条件下没有主机可导出`)
	}
	entries, warnings := buildExportEntries(rows, opts)
	if opts.CredentialFree() {
		warnings = append(warnings, exportNoCredentialWarning)
	}
	file.Warnings = dedupeWarnings(append(file.Warnings, warnings...))
	file.Content = renderExportText(entries, opts)
	file.Name = exportFileName(opts.Format, opts.IncludePrivateKey)
	logger.Info(`导出堡垒机主机清单`,
		zap.String(`format`, string(opts.Format)), zap.Int(`total`, file.Total),
		zap.Bool(`credentials`, !opts.CredentialFree()))
	return file, nil
}

// ExportText 只返回清单文本（不含私钥文件，便于测试与调用方直接落盘）
func (s *Service) ExportText(opts *ExportOptions) (string, error) {
	file, err := s.Export(opts)
	if err != nil {
		return ``, err
	}
	return file.Content, nil
}

// buildExportEntries 把数据模型转为导出素材，并收集逐条告警
func buildExportEntries(rows []*bastiondata.Host, opts *ExportOptions) ([]*exportEntry, []string) {
	entries := make([]*exportEntry, 0, len(rows))
	warnings := []string{}
	used := map[string]int{}
	for _, row := range rows {
		entry := newExportEntry(row, opts)
		entry.privateKeyPath = exportKeyPath(entry, opts, used)
		warnings = append(warnings, entry.Warnings...)
		entries = append(entries, entry)
	}
	return entries, warnings
}

// exportRows 按导出选项查询待导出的主机（不分页，按 id 升序）
func exportRows(opts *ExportOptions) ([]*bastiondata.Host, error) {
	query := &bastiondata.QueryRequest{
		Keyword: opts.Keyword,
		Size:    -1, // 负值表示不分页
	}
	if strings.Compare(opts.GroupUuid, ``) != 0 {
		query.GroupUuid = opts.GroupUuid
	}
	if strings.Compare(opts.Status, ``) != 0 {
		query.Status = &opts.Status
	}
	rows, _, err := sshhrepo.New().List(query)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// renderExportText 按格式拼装文件文本
func renderExportText(entries []*exportEntry, opts *ExportOptions) string {
	if strings.EqualFold(string(opts.Format), string(ExportFormatInventory)) {
		return renderInventory(entries)
	}
	return renderSSHConfig(entries)
}

// exportFileName 生成建议文件名。
// 含私钥时由 handler 打包 zip（清单 + keys/ 私钥文件），文件名同步改为 .zip。
func exportFileName(format ExportFormat, withKey bool) string {
	if withKey {
		return `bastion-hosts.zip`
	}
	if strings.EqualFold(string(format), string(ExportFormatInventory)) {
		return `bastion-hosts.txt`
	}
	return `ssh_config`
}

// ListExportFiles 列出导出包内的全部文件（清单 + 私钥文件）。
// 不含私钥时只有一个文件，handler 直接下发该文件即可。
func (s *Service) ListExportFiles(opts *ExportOptions) (*ExportFile, []*ExportAuxFile, error) {
	file, err := s.Export(opts)
	if err != nil {
		return nil, nil, err
	}
	aux := []*ExportAuxFile{}
	if !opts.IncludePrivateKey {
		return file, aux, nil
	}
	rows, err := exportRows(opts)
	if err != nil {
		return nil, nil, err
	}
	used := map[string]int{}
	for _, row := range rows {
		entry := newExportEntry(row, opts)
		if strings.Compare(entry.PrivateKey, ``) == 0 {
			continue
		}
		path := exportKeyPath(entry, opts, used)
		aux = append(aux, &ExportAuxFile{Name: path, Content: exportKeyFileContent(entry)})
		entry.privateKeyPath = path
	}
	// 私钥路径需要在清单渲染前确定，因此重新渲染清单文本
	entries, warnings := buildExportEntries(rows, opts)
	file.Content = renderExportText(entries, opts)
	file.Warnings = dedupeWarnings(append(file.Warnings, warnings...))
	return file, aux, nil
}

// ExportAuxFile 导出包内的附属文件（当前为私钥文件）
type ExportAuxFile struct {
	Name    string // 包内相对路径，如 keys/id_web-01
	Content []byte // 文件内容（私钥 PEM 文本）
}

// exportKeyPath 计算私钥在包内的路径；同名主机自动加序号避免互相覆盖
func exportKeyPath(entry *exportEntry, opts *ExportOptions, used map[string]int) string {
	if !opts.IncludePrivateKey || strings.Compare(entry.PrivateKey, ``) == 0 {
		return ``
	}
	name := exportKeyFileName(entry.Name)
	used[name]++
	if count := used[name]; count > 1 {
		name = name + `_` + itoaSmall(count)
	}
	return exportDefaultKeyDir + `/` + name
}

// exportKeyFileContent 私钥文件内容（补尾换行，保证是合法的 PEM 文件）
func exportKeyFileContent(entry *exportEntry) []byte {
	content := strings.TrimRight(entry.PrivateKey, "\n") + "\n"
	return []byte(content)
}

// itoaSmall 小整数转字符串（仅用于文件重名后缀）
func itoaSmall(v int) string {
	if v < 10 {
		return string(util.ToRune('0' + v))
	}
	buf := make([]byte, 0, 4)
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	return string(buf)
}

// exportSSHHeader ssh_config 文件头提示
const exportSSHHeader = `# 由 GoPanel 堡垒机导出的主机清单
# 格式：OpenSSH 客户端配置，可直接放到 ~/.ssh/config 或经 Include 引入
`

// exportInventoryHeader 逐行清单文件头
const exportInventoryHeader = `# 由 GoPanel 堡垒机导出的主机清单
# 每行一台主机：地址[:端口] 登录用户 主机名称 分组 备注
`

// exportNoCredentialWarning 未导出凭据时的统一提示
const exportNoCredentialWarning = `未导出任何凭据：新环境使用前需逐台补充密码或私钥` // #nosec G101 -- 提示文案，非凭据

// renderSSHConfig 渲染 OpenSSH 客户端配置（每台主机一个 Host 块）
func renderSSHConfig(entries []*exportEntry) string {
	buf := &strings.Builder{}
	buf.WriteString(exportSSHHeader)
	for idx, entry := range entries {
		if idx > 0 {
			buf.WriteString("\n")
		}
		entry.WriteSSHConfig(buf)
	}
	return buf.String()
}

// renderInventory 渲染逐行主机清单（字段以空白分隔，可被再次导入）
func renderInventory(entries []*exportEntry) string {
	buf := &strings.Builder{}
	buf.WriteString(exportInventoryHeader)
	for _, entry := range entries {
		buf.WriteString(entry.InventoryLine())
		buf.WriteString("\n")
	}
	return buf.String()
}

// dedupeWarnings 去掉重复告警，避免同一原因刷屏
func dedupeWarnings(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, item := range list {
		if strings.Compare(item, ``) == 0 || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
