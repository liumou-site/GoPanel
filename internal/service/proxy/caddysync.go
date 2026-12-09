// caddysync.go caddy 目标的站点扫描：官方 caddyfile 解析器（caddyconfig/caddyfile）。
//
// 解析主 Caddyfile（import 自动展开，Token 携带来源文件与行号）：
//   - 片段来源的站点块（File=片段文件）：按文件纳管，启停 / 编辑与 nginx 站点同构；
//   - 内嵌在主配置的站点块（File=主 Caddyfile）：扫描时拆分迁移为片段文件
//     （MigrateCaddyEmbedded：备份 + 检查 + 失败整体回滚 + 重载），迁移失败的
//     块跳过计数、主配置保持原样。
package proxy

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// caddyFragmentExt 面板 / 迁移写出的 caddy 站点片段扩展名（主配置 import *.caddyfile）
const caddyFragmentExt = `.caddyfile`

// caddyMainFile caddy 主配置文件路径（ConfDir 下的 Caddyfile）。
func caddyMainFile(target *websvcsrv.Target) string {
	return filepath.Join(target.ConfDir, websvcsrv.CaddyMainName)
}

// scanCaddyTarget 解析 caddy 目标并返回可纳管的站点清单（Source=片段文件宿主机路径）。
// 内嵌主配置的站点块先拆分迁移为片段（失败跳过计数），与 nginx 链路统一入库。
func (s *Service) scanCaddyTarget(target *websvcsrv.Target,
	result *SiteSyncResult) ([]servicemgrdata.SiteInfo, error) {
	mainFile := caddyMainFile(target)
	// #nosec G304 -- 路径为托管 Caddy 站点配置目录下的固定主配置名
	content, err := os.ReadFile(mainFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // 未使用 caddy 托管站点，不视为错误
		}
		return nil, fmt.Errorf(`读取主 Caddyfile 失败: %w`, err)
	}
	if err := s.migrateEmbeddedCaddyBlocks(target, mainFile, content, result); err != nil {
		result.Errors = append(result.Errors, target.Key+`: `+err.Error())
	}

	// 迁移后重新解析：站点块应全部来自片段文件
	// #nosec G304 -- 路径为托管 Caddy 站点配置目录下的固定主配置名
	content, err = os.ReadFile(mainFile)
	if err != nil {
		return nil, fmt.Errorf(`重读主 Caddyfile 失败: %w`, err)
	}
	blocks, err := caddyfile.Parse(mainFile, content)
	if err != nil {
		return nil, fmt.Errorf(`解析 Caddyfile 失败: %w`, err)
	}
	byFile := map[string]*servicemgrdata.SiteInfo{}
	for i := range blocks {
		file := blockSourceFile(&blocks[i])
		if strings.Compare(file, ``) == 0 || strings.Compare(file, mainFile) == 0 {
			// 迁移失败残留的内嵌块（或无法定位来源），无法按站点粒度纳管
			if len(blocks[i].Keys) > 0 {
				result.Skipped++
			}
			continue
		}
		site, ok := siteInfoFromBlock(&blocks[i], file)
		if !ok {
			continue // 命名路由 / 片段定义（snippet），非站点
		}
		if merged := byFile[file]; merged != nil {
			mergeSiteInfo(merged, &site)
			continue
		}
		siteCopy := site
		byFile[file] = &siteCopy
	}
	out := make([]servicemgrdata.SiteInfo, 0, len(byFile))
	for _, site := range byFile {
		out = append(out, *site)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out, nil
}

// migrateEmbeddedCaddyBlocks 把主配置内嵌的站点块拆分为片段文件（一次迁移整批原子生效）。
func (s *Service) migrateEmbeddedCaddyBlocks(target *websvcsrv.Target,
	mainFile string, content []byte, result *SiteSyncResult) error {
	blocks, err := caddyfile.Parse(mainFile, content)
	if err != nil {
		return fmt.Errorf(`解析 Caddyfile 失败: %w`, err)
	}
	var embedded []caddyfile.ServerBlock
	for i := range blocks {
		if strings.Compare(blockSourceFile(&blocks[i]), mainFile) == 0 && len(blocks[i].Keys) > 0 {
			embedded = append(embedded, blocks[i])
		}
	}
	if len(embedded) == 0 {
		return nil
	}
	if !target.Writable {
		result.Skipped += len(embedded)
		return fmt.Errorf(`配置目录不可写，%d 个内嵌站点无法拆分迁移`, len(embedded))
	}
	newMain, fragments, err := splitEmbeddedBlocks(string(content), embedded)
	if err != nil {
		result.Skipped += len(embedded)
		return err
	}
	n, err := websvcsrv.MigrateCaddyEmbedded(target, newMain, fragments)
	if err != nil {
		result.Skipped += len(embedded)
		return err
	}
	result.Migrated += n
	for _, name := range sortedFragmentNames(fragments) {
		logger.Info(`caddy 内嵌站点已拆分为片段`, zap.String(`target`, target.Key), zap.String(`file`, name))
	}
	return nil
}

// sortedFragmentNames 片段文件名排序（日志输出稳定）。
func sortedFragmentNames(fragments map[string]string) []string {
	names := make([]string, 0, len(fragments))
	for name := range fragments {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
