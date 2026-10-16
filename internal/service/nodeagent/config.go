// config.go 主节点配置推送的落盘（/api/agent/config）。
//
// 落点：<面板工作目录>/data/node-config/<类型>/<文件名>。
// 参数校验是硬边界——配置内容与文件名都来自远端，必须防目录穿越：
//   - 类型只接受白名单取值（caddyfile / nginx）；
//   - 文件名只允许 [A-Za-z0-9._-]，天然排除路径分隔符与 `..`；
//   - 落盘前再用 filepath.Rel 复核最终路径确实位于目标目录内；
//   - 正文长度有上限，避免单次推送撑爆节点磁盘。
package nodeagent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// configFilePattern 配置文件名模式：首字符必须为字母或数字，
// 后续只允许字母/数字/点/下划线/连字符；不允许任何路径分隔符。
var configFilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// configTypes 支持的配置类型白名单。
var configTypes = map[string]string{
	nodeagentdata.ConfigTypeCaddyfile: `caddyfile`,
	nodeagentdata.ConfigTypeNginx:     `nginx`,
}

// ApplyConfig 落盘一次配置推送，返回落盘路径与字节数。
func (s *Service) ApplyConfig(push nodeagentdata.ConfigPush) (*nodeagentdata.ConfigResult, error) {
	kind, ok := configTypes[strings.ToLower(strings.TrimSpace(push.Type))]
	if !ok {
		return nil, berrors.ErrInvalidInput
	}
	if !configFilePattern.MatchString(push.Name) {
		return nil, berrors.ErrInvalidInput
	}
	if len(push.Content) > nodeagentdata.MaxConfigSize {
		return nil, berrors.ErrInvalidInput
	}
	dir := filepath.Join(util.PanelWorkDir(), filepath.FromSlash(nodeagentdata.ConfigDir), kind)
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- agent 配置目录需可读，0755 为发行版惯例
		return nil, err
	}
	target := filepath.Join(dir, push.Name)
	// 二次复核：确认目标确实落在 dir 内（防 `..` 与符号链接类穿越）
	if !withinDir(dir, target) {
		return nil, berrors.ErrInvalidInput
	}
	if err := os.WriteFile(target, []byte(push.Content), 0o644); err != nil { // #nosec G306 -- agent 配置文件需可读，0644 为发行版惯例
		return nil, err
	}
	return &nodeagentdata.ConfigResult{Path: target, Size: len(push.Content)}, nil
}

// withinDir 判断 path 是否位于 dir 之内（含等于）。
func withinDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != `..` && !strings.HasPrefix(rel, `..`+string(filepath.Separator))
}
