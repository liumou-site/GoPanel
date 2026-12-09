// bastion_export.go 堡垒机主机清单导出的服务层门面。
//
// 导出的产物可能不止一个文件：
//   - 纯清单（ssh_config / inventory）：单个文本文件；
//   - 勾选私钥：清单 + keys/<主机名> 私钥文件，由 handler 打包为 zip。
//
// 因此这里统一返回「文件列表」，handler 按文件数量决定直接下发还是打包。
package bastion

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// BastionExportFile 导出产物中的单个文件
type BastionExportFile struct {
	Name    string // 文件（或包内路径）名
	Content []byte // 文件二进制内容
}

// BastionExportResult 导出结果（清单文本 + 可选附属文件）
type BastionExportResult struct {
	Name     string               `json:"name"`     // 建议文件名（单文件时的文件名 / zip 包名）
	Format   string               `json:"format"`   // 实际导出格式
	Total    int                  `json:"total"`    // 导出的主机数量
	Content  string               `json:"content"`  // 清单文本；含私钥打包后被替换为 base64 zip
	Encoding string               `json:"encoding"` // 空表示纯文本；base64 表示需要前端解码的 zip
	Files    []*BastionExportFile `json:"-"`        // 产物文件列表（仅 handler 打包 zip 用，不回传前端）
	Warnings []string             `json:"warnings"` // 导出告警（未导出凭据、凭据解密失败等）
}

// BastionHostExport 导出主机清单（默认不含凭据）
func BastionHostExport(opts *ExportOptions) (*BastionExportResult, error) {
	file, aux, err := BastionSvc.ListExportFiles(opts)
	if err != nil {
		return nil, err
	}
	result := &BastionExportResult{
		Name:     file.Name,
		Format:   string(file.Format),
		Total:    file.Total,
		Content:  file.Content,
		Warnings: file.Warnings,
	}
	result.Files = append(result.Files, &BastionExportFile{
		Name:    bastionExportListName(file),
		Content: []byte(file.Content),
	})
	for _, item := range aux {
		result.Files = append(result.Files, &BastionExportFile{Name: item.Name, Content: item.Content})
	}
	logger.Info(`导出堡垒机主机清单`,
		zap.String(`format`, result.Format), zap.Int(`total`, result.Total),
		zap.Int(`files`, len(result.Files)))
	return result, nil
}

// bastionExportListName 清单文件在导出包内的文件名
func bastionExportListName(file *ExportFile) string {
	if strings.Compare(string(file.Format), string(ExportFormatInventory)) == 0 {
		return `bastion-hosts.txt`
	}
	return `ssh_config`
}
