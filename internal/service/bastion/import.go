// import.go 主机清单导入的核心流程：解析 → 规范化 → 去重 → 落库。
//
// 支持两种清单来源：
//   - ssh_config：本地 ~/.ssh/config（或 Include 的片段文件），按 Host 块解析；
//   - inventory ：自建文本清单，每行一台主机，字段以空白或逗号分隔。
//
// 库中已存在的同名主机视为重复（skip）；同名但地址/端口/用户不同时，
// 依据 overwrite 选项决定「更新」还是「跳过」，绝不静默覆盖用户数据。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"
)

// importDefaultPort SSH 默认端口
const importDefaultPort = 22

// ParseImportContent 解析清单内容为标准化主机列表（不做落库）。
// format 为空时沿用 opts.Format，再为空则按内容自动识别。
func ParseImportContent(content string, format ImportFormat, opts *ImportOptions) (ImportFormat, []*ImportedHost, error) {
	if opts == nil {
		opts = &ImportOptions{}
	}
	opts.Normalize()
	if strings.Compare(string(format), ``) == 0 {
		format = opts.Format
	}
	content = normalizeNewlines(content)
	if strings.Compare(strings.TrimSpace(content), ``) == 0 {
		return format, nil, ErrInvalidInput
	}
	actual := format
	if strings.EqualFold(string(actual), string(ImportFormatAuto)) {
		actual = detectImportFormat(content)
	}
	if strings.EqualFold(string(actual), string(ImportFormatAuto)) {
		actual = detectImportFormat(content)
	}
	var rows []*ImportedHost
	switch actual {
	case ImportFormatSSHConfig:
		rows = parseSSHConfig(content)
	case ImportFormatInventory:
		rows = parseInventory(content)
	default:
		return actual, nil, ErrInvalidInput
	}
	applyImportOptions(rows, opts)
	return actual, rows, nil
}

// Import 解析清单并批量写入堡垒机主机列表。
//
// overwrite 为 false 时，同名主机（无论地址是否一致）一律跳过；
// 为 true 时，仅当地址/端口/用户与库中存在差异才执行覆盖更新。
func (s *Service) Import(content string, opts *ImportOptions) (*ImportResult, error) {
	if opts == nil {
		opts = &ImportOptions{}
	}
	format, rows, err := ParseImportContent(content, opts.Format, opts)
	if err != nil {
		logger.Warn(`解析主机清单失败`, zap.Error(err))
		return nil, err
	}
	result := &ImportResult{
		Format: format,
		Total:  len(rows),
		Items:  make([]*ImportResultItem, 0, len(rows)),
	}
	if strings.Compare(string(opts.GroupMode), string(ImportGroupOverwrite)) == 0 {
		result.GroupUuid = opts.GroupUuid
	}
	if !importHasCredential(opts) {
		result.Warnings = append(result.Warnings,
			`未提供统一密码或私钥：主机仅导入地址与用户，需在列表中逐台补充凭据后才能连接`)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		item := importOne(row, opts, seen)
		result.Items = append(result.Items, item)
		switch item.Action {
		case importActionCreated:
			result.Created++
		case importActionUpdated:
			result.Updated++
		case importActionSkipped:
			result.Skipped++
		default:
			result.Failed++
		}
	}
	logger.Info(`导入 SSH 主机完成`,
		zap.String(`format`, string(format)), zap.Int(`total`, result.Total),
		zap.Int(`created`, result.Created), zap.Int(`updated`, result.Updated),
		zap.Int(`skipped`, result.Skipped), zap.Int(`failed`, result.Failed))
	return result, nil
}

// 单条处理结果的取值
const (
	importActionCreated = `created`
	importActionUpdated = `updated`
	importActionSkipped = `skipped`
	importActionFailed  = `failed`
)

// importOne 落库单台主机，返回该条处理结果
func importOne(row *ImportedHost, opts *ImportOptions, seen map[string]bool) *ImportResultItem {
	item := &ImportResultItem{
		Name: row.Name, Host: row.Host, Port: row.Port, Line: row.Line,
	}
	if strings.Compare(row.SkipReason, ``) != 0 {
		item.Action = importActionSkipped
		item.Message = row.SkipReason
		return item
	}
	if strings.Compare(row.Name, ``) == 0 || strings.Compare(row.Host, ``) == 0 {
		item.Action = importActionSkipped
		item.Message = `缺少主机名称或地址`
		return item
	}
	if seen[row.Name] {
		item.Action = importActionSkipped
		item.Message = `清单内名称重复`
		return item
	}
	seen[row.Name] = true

	groupUuid, err := resolveImportGroupUuid(row, opts)
	if err != nil {
		item.Action = importActionFailed
		item.Message = `解析分组失败`
		return item
	}
	in := &HostInput{
		Name: row.Name, Host: row.Host, Port: row.Port, Username: row.Username,
		AuthType: row.AuthType, GroupUuid: groupUuid, Remark: row.Remark,
	}
	if strings.Compare(in.AuthType, ``) == 0 {
		in.AuthType = bastiondata.AuthPassword
	}
	if row.HasCred {
		in.Password = opts.Password
		in.PrivateKey = opts.PrivateKey
		in.Passphrase = opts.Passphrase
	} else {
		// 清单通常不含凭据：此时仍允许落库，仅登记地址与用户，
		// 由用户在主机列表逐台补录密码 / 私钥（跳过 Create 的凭据必填校验）
		in.AllowEmptyCredential = true
	}
	old, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Name: &in.Name})
	switch {
	case err == nil && old != nil:
		return importExisting(item, old, in, opts)
	case err != nil && !errors.Is(err, berrors.ErrNotFound):
		item.Action = importActionFailed
		item.Message = `查询同名主机失败`
		return item
	}
	view, err := (&Service{}).Create(in)
	if err != nil {
		item.Action = importActionFailed
		item.Message = importErrorMessage(err)
		return item
	}
	item.Action = importActionCreated
	item.Name = view.Name
	item.Message = `新增成功`
	return item
}

// importExisting 处理同名主机：按 overwrite 决定覆盖更新或跳过
func importExisting(item *ImportResultItem, old *bastiondata.Host, in *HostInput, opts *ImportOptions) *ImportResultItem {
	if !opts.OverwriteFlag {
		item.Action = importActionSkipped
		item.Message = `同名主机已存在`
		return item
	}
	if strings.Compare(old.Host, in.Host) == 0 && old.Port == in.Port && strings.Compare(old.Username, in.Username) == 0 &&
		strings.Compare(old.AuthType, in.AuthType) == 0 {
		item.Action = importActionSkipped
		item.Message = `同名主机地址与用户一致，无需更新`
		return item
	}
	uuid := old.Uuid
	if _, err := (&Service{}).Update(uuid, in); err != nil {
		item.Action = importActionFailed
		item.Message = importErrorMessage(err)
		return item
	}
	item.Action = importActionUpdated
	item.Message = `已覆盖更新`
	return item
}

// importErrorMessage 把业务错误转成可读的逐条提示
func importErrorMessage(err error) string {
	switch err {
	case ErrConflict:
		return `主机名称已存在`
	case ErrInvalidInput:
		return `主机信息不合法（地址、端口或用户名）`
	case ErrCredentialMissing:
		return `缺少登录凭据`
	case ErrNotFound:
		return `目标主机不存在`
	}
	return err.Error()
}

// importHasCredential 判断导入选项是否提供了可用的统一凭据
func importHasCredential(opts *ImportOptions) bool {
	switch opts.AuthType {
	case bastiondata.AuthPassword:
		return strings.Compare(strings.TrimSpace(opts.Password), ``) != 0
	case bastiondata.AuthKey:
		return strings.Compare(strings.TrimSpace(opts.PrivateKey), ``) != 0
	}
	return false
}

// resolveImportGroupUuid 解析本次导入主机最终归入的分组UUID。
//   - overwrite：统一使用 opts.GroupUuid（前端已选定）；
//   - ignore  ：一律无分组；
//   - keep    ：按清单解析到的分组名 find-or-create 取 uuid。
func resolveImportGroupUuid(row *ImportedHost, opts *ImportOptions) (string, error) {
	switch opts.GroupMode {
	case ImportGroupOverwrite:
		return opts.GroupUuid, nil
	case ImportGroupIgnore:
		return ``, nil
	default:
		return ensureGroupUuidByName(row.Group)
	}
}
