// config_export.go 数据库 → 本地 Caddyfile 的增量导出。
// 从 config_sync.go 抽离以控制单文件行数。
package configsync

import (
	"os"
	"path/filepath"
	"strings"

	configsyncdata "cnb.cool/liumou178/GoPanel/internal/model/configsync"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"

	"go.uber.org/zap"
)

// exportResult 单个代理的导出结果
type exportResult struct {
	FileName string // 导出文件名（<名称>.caddyfile）
	Status   string // created / skipped / unchanged / error
	Content  string // 写出的配置内容（错误时为空）
	Error    string // 错误信息（成功时为空）
}

// ExportToLocal 将数据库中的代理增量导出为本地 Caddyfile。
// 每个代理一个文件（<名称>.caddyfile）；同名文件已存在时：
//   - 内容与数据库渲染结果一致 → 不计入变更（幂等，不重写文件）；
//   - 内容不一致 → 跳过并计入 SkippedFiles，绝不覆盖本地改动；
//   - 仅"注释头 + 禁用标记"差异（status 变更）→ 刷新文件，保证导出结果与数据库一致。
//
// 输出目录为「面板托管的 caddy 配置目录」：自定义了 caddy 配置目录时写入该目录，
// 否则写入内置目录 data/caddy。
func (s *ConfigSyncService) ExportToLocal() (*configsyncdata.Result, error) {
	result := &configsyncdata.Result{}
	dir := configpath.LocalConfigDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	result.Targets = append(result.Targets, dir)
	proxies, _, err := proxyrepo.New().List(&proxydata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	for _, proxy := range proxies {
		item := s.exportProxy(dir, proxy)
		if strings.Compare(item.Error, ``) != 0 {
			result.Errors = append(result.Errors, item.FileName+`: `+item.Error)
			continue
		}
		switch item.Status {
		case `created`:
			result.ImportedFiles++
			result.Files = append(result.Files, item.FileName)
			logger.Info(`导出代理配置成功`, zap.String(`file`, item.FileName), zap.String(`proxy`, proxy.Name))
		case `unchanged`:
			result.UnchangedFiles++
		default:
			result.SkippedFiles++
			logger.Warn(`导出跳过：本地文件与数据库渲染结果不一致`,
				zap.String(`file`, item.FileName), zap.String(`proxy`, proxy.Name))
		}
	}
	return result, nil
}

// exportProxy 渲染并写出单个代理的配置文件（已存在时按内容是否一致决定跳过或刷新）
func (s *ConfigSyncService) exportProxy(dir string, proxy *proxydata.ReverseProxy) *exportResult {
	fileName := safeFileName(proxy.Name) + `.caddyfile`
	path := filepath.Join(dir, fileName)
	content, err := s.renderProxy(proxy, NewRenderTarget(`caddy`))
	if err != nil {
		logger.Warn(`生成代理配置失败`, zap.Uint(`id`, proxy.Id), zap.Error(err))
		return &exportResult{FileName: fileName, Status: `error`, Error: err.Error()}
	}
	// #nosec G304 -- 路径为导出目标文件（由本包拼接的固定文件名）
	existing, err := os.ReadFile(path)
	if err == nil {
		if strings.Compare(string(existing), content) == 0 {
			return &exportResult{FileName: fileName, Status: `unchanged`}
		}
		if strings.Compare(referenceContent(string(existing)), referenceContent(content)) == 0 {
			// 忽略 status 指纹行后内容一致：仅状态变更，刷新文件保持与库一致
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				return &exportResult{FileName: fileName, Status: `error`, Error: err.Error()}
			}
			return &exportResult{FileName: fileName, Status: `created`, Content: content}
		}
		return &exportResult{FileName: fileName, Status: `skipped`}
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		logger.Error(`写出配置文件失败`, zap.String(`file`, fileName), zap.Error(err))
		return &exportResult{FileName: fileName, Status: `error`, Error: err.Error()}
	}
	return &exportResult{FileName: fileName, Status: `created`, Content: content}
}

// referenceContent 去掉 status 指纹行后的配置正文。
// 只有"正文完全一致、仅状态指纹不同"的文件才允许刷新（状态同步）；
// 本地对配置主体做过任何手工改动时都保持不动，绝不覆盖。
func referenceContent(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), `# status: `) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
