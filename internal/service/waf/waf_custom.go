// waf_custom.go 自定义规则管理（落库 + 渲染刷新）。
//
// 自定义规则以 SecLang 单条保存（SecRule / SecAction 等），渲染进
// data/waf/custom.conf 由全局规则 Include；保存 / 删除后自动刷新规则文件，
// 但 Web 服务重载由用户显式执行「应用」（Apply），避免频繁 reload。
package waf

import (
	"strings"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"cnb.cool/liumou178/GoPanel/internal/repository/waf"
)

// maxRuleLength 单条规则最大长度（4KB，超出拒绝）。
const maxRuleLength = 4096

// CustomRules 分页查询自定义规则。
func (s *Service) CustomRules(query *wafdata.WafRuleQuery) ([]wafdata.WafCustomRuleItem, int64, error) {
	rows, total, err := waf.New().ListCustomRules(query)
	if err != nil {
		return nil, 0, err
	}
	items := make([]wafdata.WafCustomRuleItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, wafdata.WafCustomRuleItem{
			Id:      r.Id,
			Name:    r.Name,
			Rule:    r.Rule,
			Enabled: orOff(r.Enabled),
			Remark:  r.Remark,
			Updated: r.Updated,
			Preview: previewRule(r.Rule),
		})
	}
	return items, total, nil
}

// SaveCustomRule 新增 / 更新自定义规则（id=0 新增），保存后刷新规则文件。
func (s *Service) SaveCustomRule(id uint, in *wafdata.WafCustomRuleSave) (*wafdata.WafCustomRule, error) {
	if err := validateCustomRule(in); err != nil {
		return nil, err
	}
	repo := waf.New()
	rule := &wafdata.WafCustomRule{
		Id:      id,
		Name:    strings.TrimSpace(in.Name),
		Rule:    strings.TrimSpace(in.Rule),
		Enabled: orOff(in.Enabled),
		Remark:  strings.TrimSpace(in.Remark),
	}
	var err error
	if id == 0 {
		err = repo.CreateCustomRule(rule)
	} else {
		existing, gerr := repo.GetCustomRule(id)
		if gerr != nil {
			return nil, gerr
		}
		rule.Created = existing.Created
		err = repo.UpdateCustomRule(rule)
	}
	if err != nil {
		return nil, err
	}
	if cerr := s.WriteCustomConf(); cerr != nil {
		return nil, cerr
	}
	return rule, nil
}

// DeleteCustomRule 删除自定义规则并刷新规则文件。
func (s *Service) DeleteCustomRule(id uint) error {
	if err := waf.New().DeleteCustomRule(id); err != nil {
		return err
	}
	return s.WriteCustomConf()
}

// validateCustomRule 校验自定义规则入参。
func validateCustomRule(in *wafdata.WafCustomRuleSave) error {
	if in == nil {
		return errInvalid(`参数不能为空`)
	}
	if strings.Compare(strings.TrimSpace(in.Name), ``) == 0 {
		return errInvalid(`规则名称不能为空`)
	}
	rule := strings.TrimSpace(in.Rule)
	if strings.Compare(rule, ``) == 0 {
		return errInvalid(`规则内容不能为空`)
	}
	if len(rule) > maxRuleLength {
		return errInvalid(`规则内容过长（上限 4096 字符）`)
	}
	if strings.Compare(in.Enabled, ``) != 0 && strings.Compare(in.Enabled, wafdata.FlagOn) != 0 && strings.Compare(in.Enabled, wafdata.FlagOff) != 0 {
		return errInvalid(`enabled 只接受 on / off`)
	}
	return nil
}

// previewRule 规则内容截断预览（前 100 字符单行）。
func previewRule(rule string) string {
	rule = strings.ReplaceAll(rule, "\n", ` `)
	rule = strings.ReplaceAll(rule, "\r", ` `)
	r := []rune(rule)
	if len(r) > 100 {
		return string(r[:100]) + `…`
	}
	return rule
}
