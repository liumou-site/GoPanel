// store_ai_binding.go 已安装应用更换 AI 平台账户绑定：
// 校验账户 → 重写 .env 中的托管变量 → 回写安装记录。
package service

import (
	"fmt"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// InstalledAIBindingForm 更换绑定的请求。
type InstalledAIBindingForm struct {
	AccountUuid string `json:"account_uuid"`
	Model       string `json:"model"`
}

// SwitchInstalledAIBinding 更换已安装应用绑定的已验证账户，并重写变量文件。
func (s *StoreService) SwitchInstalledAIBinding(id uint, form *InstalledAIBindingForm) (*StorePlanAI, error) {
	if form == nil {
		return nil, fmt.Errorf(`参数不合法`)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	spec := &StoreAppSpec{AI: &StoreAI{}}
	if app, aerr := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident}); aerr == nil {
		if parsed, perr := ParseStoreApp([]byte(app.Spec)); perr == nil && parsed.AI != nil {
			spec = parsed
		}
	}
	resolved, err := resolveStoreAI(spec, &StoreApplyRequest{
		AIAccountUuid: form.AccountUuid, AIModel: form.Model,
	})
	if err != nil {
		return nil, err
	}
	if resolved == nil {
		return nil, fmt.Errorf(`请选择要绑定的 AI 平台账户`)
	}
	env, err := s.ReadInstalledEnv(id)
	if err != nil {
		return nil, err
	}
	merged, _ := envfile.Merge(env.Content, resolved.vars)
	if err = s.SaveInstalledEnv(id, merged); err != nil {
		return nil, err
	}
	installed.AIAccountUuid, installed.AIModel = resolved.link.AccountUuid, resolved.link.Model
	if err = storeinstalledrepo.New().Upsert(installed); err != nil {
		return nil, err
	}
	return resolved.link, nil
}
