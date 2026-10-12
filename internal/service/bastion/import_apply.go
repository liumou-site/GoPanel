// import_apply.go 导入选项（统一凭据 / 分组策略 / 备注）的应用逻辑。
package bastion

import (
	"fmt"
	"strings"

	bastiondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/bastion"
)

// applyImportOptions 把统一凭据 / 分组策略 / 用户覆盖写入解析结果
func applyImportOptions(rows []*ImportedHost, opts *ImportOptions) {
	for _, row := range rows {
		if opts.Username != `` {
			row.Username = opts.Username
		}
		if row.Username == `` {
			row.Username = `root`
		}
		applyImportCredential(row, opts)
		applyImportGroup(row, opts)
		if opts.Remark != `` {
			row.Remark = opts.Remark
		}
		if row.Name == `` {
			row.Name = row.Host
		}
	}
}

// applyImportCredential 应用统一凭据
func applyImportCredential(row *ImportedHost, opts *ImportOptions) {
	switch opts.AuthType {
	case ``:
		// 未指定统一认证方式：按主机清单只导入地址与用户，凭据稍后逐台补充
		row.AuthType = bastiondata.AuthPassword
		row.HasCred = false
	case bastiondata.AuthPassword:
		row.AuthType = bastiondata.AuthPassword
		row.HasCred = strings.TrimSpace(opts.Password) != ``
		row.Passphrase = ``
	case bastiondata.AuthKey:
		row.AuthType = bastiondata.AuthKey
		row.HasCred = strings.TrimSpace(opts.PrivateKey) != ``
		row.Passphrase = opts.Passphrase
	default:
		row.AuthType = bastiondata.AuthPassword
		row.SkipReason = fmt.Sprintf(`不支持的认证方式 %q`, opts.AuthType)
	}
	if !row.HasCred && row.SkipReason == `` {
		row.Remark = appendRemark(row.Remark, `导入时未提供凭据，需后续补充`)
	}
}

// applyImportGroup 按分组策略处理清单分组（row.Group 始终是外部文件里的分组名）
func applyImportGroup(row *ImportedHost, opts *ImportOptions) {
	switch opts.GroupMode {
	case ImportGroupOverwrite:
		// 统一归入 opts.GroupUuid，清单里的分组名不再使用
		row.Group = ``
	case ImportGroupIgnore:
		row.Group = ``
	}
}

// appendRemark 追加备注文本
func appendRemark(remark, text string) string {
	if strings.Contains(remark, text) {
		return remark
	}
	if remark == `` {
		return text
	}
	return remark + `; ` + text
}
