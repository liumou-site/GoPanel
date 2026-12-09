// Package waf Web 应用防火墙管理（Coraza 引擎 + coraza-nginx 连接器）。
//
// 面板以「全局 + 站点级」两层管理 WAF：
//   - 全局：开关 / 模式（detect 检测、block 拦截）/ OWASP CRS 规则集 / 审计日志；
//   - 站点级：反向代理站点逐个开关与模式覆盖；
//   - 规则：自定义规则落库后渲染进规则文件，CRS 一键下载更新；
//   - 生效：渲染规则文件 → nginx -t 校验 → reload（引擎模块由 InstallEngine 安装）。
//
// 规则文件全部位于 data/waf/：waf.conf（全局规则，coraza_rules_file 引用）、
// custom.conf（自定义规则）、crs/（OWASP CRS 规则集）、audit/（审计日志）。
package waf

import (
	"os"
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"cnb.cool/liumou178/GoPanel/internal/repository/waf"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// Service WAF 管理服务。
type Service struct{}

// New 创建 WAF 服务。
func New() *Service { return &Service{} }

// ---- 路径 ----

// dataDir WAF 数据根目录（与商店 data/store 同级，相对进程工作目录）。
func dataDir() string { return filepath.Join(`data`, `waf`) }

// globalConfPath 全局规则文件（coraza_rules_file 引用）。
func globalConfPath() string { return filepath.Join(dataDir(), `waf.conf`) }

// customConfPath 自定义规则渲染文件（全局规则 Include 引入）。
func customConfPath() string { return filepath.Join(dataDir(), `custom.conf`) }

// crsDir OWASP CRS 规则集目录。
func crsDir() string { return filepath.Join(dataDir(), `crs`) }

// auditDir 审计日志目录。
func auditDir() string { return filepath.Join(dataDir(), `audit`) }

// ensureDirs 确保 WAF 数据目录存在。
func ensureDirs() error {
	for _, d := range []string{dataDir(), auditDir()} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	return nil
}

// ---- 状态 ----

// Status 组装引擎 / 规则集 / 规则 / 日志的总体状态。
func (s *Service) Status() (*wafdata.WafStatus, error) {
	installed, version, kind := s.DetectEngine()
	runMode, container := s.EngineRunMode()
	crsInstalled, crsVersion := s.CrsStatus()
	customCount, err := waf.New().CountCustomRules()
	if err != nil {
		return nil, err
	}
	return &wafdata.WafStatus{
		EngineInstalled: installed,
		ModuleVersion:   version,
		ServerKind:      kind,
		RunMode:         runMode,
		Container:       container,
		CrsInstalled:    crsInstalled,
		CrsVersion:      crsVersion,
		CustomRuleCount: int(customCount),
		LogCount:        s.LogCount(),
	}, nil
}

// ---- 设置 ----

// GetSettings 读取全局设置（缺省：关闭 / 检测模式）。
func (s *Service) GetSettings() (*wafdata.WafSettings, error) {
	row, err := waf.New().GetSetting()
	if err != nil {
		return nil, err
	}
	return &wafdata.WafSettings{
		Enabled:           orOff(row.Enabled),
		Mode:              orMode(row.Mode),
		CrsEnabled:        orOff(row.CrsEnabled),
		AuditEnabled:      orOff(row.AuditEnabled),
		RequestBodyAccess: orOff(row.RequestBodyAccess),
	}, nil
}

// SaveSettings 校验并保存全局设置。
func (s *Service) SaveSettings(in *wafdata.WafSettingsSave) (*wafdata.WafSettings, error) {
	if err := validateSettings(in); err != nil {
		return nil, err
	}
	repo := waf.New()
	row, err := repo.GetSetting()
	if err != nil {
		return nil, err
	}
	row.Enabled = orOff(in.Enabled)
	row.Mode = orMode(in.Mode)
	row.CrsEnabled = orOff(in.CrsEnabled)
	row.AuditEnabled = orOff(in.AuditEnabled)
	row.RequestBodyAccess = orOff(in.RequestBodyAccess)
	if err := repo.SaveSetting(row); err != nil {
		return nil, err
	}
	return s.GetSettings()
}

// validateSettings 校验全局设置取值。
func validateSettings(in *wafdata.WafSettingsSave) error {
	if in == nil {
		return nil // 全部缺省
	}
	if strings.Compare(in.Enabled, ``) != 0 && strings.Compare(in.Enabled, wafdata.FlagOn) != 0 && strings.Compare(in.Enabled, wafdata.FlagOff) != 0 {
		return errInvalid(`enabled 只接受 on / off`)
	}
	if strings.Compare(in.Mode, ``) != 0 && strings.Compare(in.Mode, wafdata.ModeDetect) != 0 && strings.Compare(in.Mode, wafdata.ModeBlock) != 0 {
		return errInvalid(`mode 只接受 detect / block`)
	}
	for _, f := range []string{in.CrsEnabled, in.AuditEnabled, in.RequestBodyAccess} {
		if strings.Compare(f, ``) != 0 && strings.Compare(f, wafdata.FlagOn) != 0 && strings.Compare(f, wafdata.FlagOff) != 0 {
			return errInvalid(`on/off 开关取值非法`)
		}
	}
	return nil
}

// orOff 空值归一为 off。
func orOff(v string) string {
	if strings.Compare(strings.TrimSpace(v), ``) == 0 {
		return wafdata.FlagOff
	}
	return strings.TrimSpace(v)
}

// orMode 空值归一为 detect。
func orMode(v string) string {
	if strings.Compare(strings.TrimSpace(v), ``) == 0 {
		return wafdata.ModeDetect
	}
	return strings.TrimSpace(v)
}

// ---- 生效 ----

// Apply 渲染全部规则文件并重载 Web 服务。
// 引擎未安装时只写文件不重载（返回说明信息）。
func (s *Service) Apply() (string, error) {
	if err := ensureDirs(); err != nil {
		return ``, err
	}
	row, err := waf.New().GetSetting()
	if err != nil {
		return ``, err
	}
	if err := s.WriteGlobalConf(row); err != nil {
		return ``, err
	}
	if err := s.WriteCustomConf(); err != nil {
		return ``, err
	}
	t := resolveEngineTarget()
	installed, _, kind := s.DetectEngine()
	if !installed {
		return `规则文件已生成；coraza-nginx 引擎未安装，需先安装引擎并注入 load_module 后重载生效`, nil
	}
	if strings.Compare(kind, ``) == 0 || t == nil {
		return `规则文件已生成；未检测到运行的 nginx/openresty 服务`, nil
	}
	// 容器形态：规则目录未挂载进容器时无法生效，给出模板约定说明
	if !t.mounted() {
		return containerMountHint(t), nil
	}
	if err := s.Reload(kind); err != nil {
		return ``, err
	}
	return `规则已生成并重载 Web 服务`, nil
}

// WriteGlobalConf 渲染并写入全局规则文件（幂等，每次全量重写）。
func (s *Service) WriteGlobalConf(row *wafdata.WafSetting) error {
	content := s.RenderGlobalConf(wafdata.RenderGlobalConfParams{
		Enabled:      orOff(row.Enabled),
		Mode:         orMode(row.Mode),
		CrsEnabled:   orOff(row.CrsEnabled),
		AuditEnabled: orOff(row.AuditEnabled),
		RequestBody:  orOff(row.RequestBodyAccess),
	}, s.currentWafRoot())
	return writeFile(globalConfPath(), content)
}

// currentWafRoot 当前生效目标视角下 data/waf 的引用根：
// 原生返回空串（渲染沿用相对路径）；容器返回容器内逻辑根（约定 /waf）。
func (s *Service) currentWafRoot() string {
	t := resolveEngineTarget()
	if t == nil || strings.Compare(t.runMode, servicemgrdata.ModeDocker) != 0 {
		return ``
	}
	return t.logicalDataDir()
}

// WriteCustomConf 从数据库渲染自定义规则文件。
func (s *Service) WriteCustomConf() error {
	rules, _, err := waf.New().ListCustomRules(&wafdata.WafRuleQuery{Enabled: `all`, Page: 1, PageSize: 1000})
	if err != nil {
		return err
	}
	return writeFile(customConfPath(), RenderCustomConf(rules))
}

// writeFile 写文件（目录不存在则创建）。
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil { // #nosec G306 -- coraza 规则文件由 nginx worker 读取，0640 为最小可用权限
		logger.Warn(`写入 WAF 规则文件失败`, zap.String(`path`, path), zap.Error(err))
		return err
	}
	return nil
}
