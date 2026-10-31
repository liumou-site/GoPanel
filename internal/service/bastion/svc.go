package bastion

import (
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"go.uber.org/zap"
)

// BastionSvc 堡垒机 SSH 主机管理服务（单例）
var BastionSvc = NewService()

// BastionStatus 堡垒机概览（主机数量分布 + 安全码状态）
func BastionStatus() (*StatusView, error) {
	return BastionSvc.Status()
}

// BastionHostList 分页查询受管主机
func BastionHostList(query *bastiondata.QueryRequest) ([]*HostView, int64, error) {
	return BastionSvc.List(query)
}

// BastionHostCreate 新增受管主机
func BastionHostCreate(in *HostInput) (*HostView, error) {
	view, err := BastionSvc.Create(in)
	if err != nil {
		return nil, err
	}
	logger.Info(`新增堡垒机主机成功`, zap.Uint(`id`, view.Id), zap.String(`name`, view.Name))
	return view, nil
}

// BastionHostUpdate 编辑受管主机
func BastionHostUpdate(uuid string, in *HostInput) (*HostView, error) {
	view, err := BastionSvc.Update(uuid, in)
	if err != nil {
		return nil, err
	}
	logger.Info(`更新堡垒机主机成功`, zap.String(`uuid`, uuid), zap.String(`name`, view.Name))
	return view, nil
}

// BastionHostDelete 删除受管主机
func BastionHostDelete(uuid string) error {
	if err := BastionSvc.Delete(uuid); err != nil {
		return err
	}
	logger.Info(`删除堡垒机主机成功`, zap.String(`uuid`, uuid))
	return nil
}

// BastionHostCheck 检测受管主机连通性
func BastionHostCheck(uuid string) (*CheckResult, error) {
	return BastionSvc.Check(uuid)
}

// BastionHostPassphrase 读取主机已托管的私钥口令（解密；未设置返回空串）。
func BastionHostPassphrase(uuid string) (string, error) {
	pass, err := BastionSvc.Passphrase(uuid)
	if err != nil {
		return "", err
	}
	logger.Info(`读取堡垒机主机私钥口令`, zap.String(`uuid`, uuid))
	return pass, nil
}

// BastionHostImport 解析上传的主机清单并批量导入受管主机
func BastionHostImport(content string, opts *ImportOptions) (*ImportResult, error) {
	result, err := BastionSvc.Import(content, opts)
	if err != nil {
		logger.Warn(`导入堡垒机主机失败`, zap.Error(err))
		return nil, err
	}
	logger.Info(`导入堡垒机主机完成`,
		zap.Int(`created`, result.Created), zap.Int(`updated`, result.Updated),
		zap.Int(`skipped`, result.Skipped), zap.Int(`failed`, result.Failed))
	return result, nil
}

// BastionGroups 已使用的分组列表
func BastionGroups() ([]string, error) {
	return BastionSvc.Groups()
}

// BastionGroupList 分组列表（含主机数）
func BastionGroupList() ([]*bastiondata.GroupItem, error) {
	return BastionSvc.GroupList()
}

// BastionGroupCreate 创建分组
func BastionGroupCreate(name string) (*bastiondata.GroupItem, error) {
	item, err := BastionSvc.GroupCreate(name)
	if err != nil {
		return nil, err
	}
	logger.Info(`创建堡垒机分组成功`, zap.Uint(`id`, item.Id), zap.String(`name`, item.Name))
	return item, nil
}

// BastionGroupRename 重命名分组（级联更新组内主机）
func BastionGroupRename(id uint, name string) (*bastiondata.GroupItem, error) {
	item, err := BastionSvc.GroupRename(id, name)
	if err != nil {
		return nil, err
	}
	logger.Info(`重命名堡垒机分组成功`, zap.Uint(`id`, id), zap.String(`name`, item.Name))
	return item, nil
}

// BastionGroupDelete 删除分组（组内主机分组清空，主机保留）
func BastionGroupDelete(id uint) error {
	if err := BastionSvc.GroupDelete(id); err != nil {
		return err
	}
	logger.Info(`删除堡垒机分组成功`, zap.Uint(`id`, id))
	return nil
}

// BastionSecurityView 安全码配置视图
func BastionSecurityView() *SecurityView {
	return &SecurityView{
		Enabled: SecurityEnabled(),
	}
}

// BastionSetSecurityCode 设置安全码
func BastionSetSecurityCode(code string, enabled bool) (*SecurityView, error) {
	view, err := BastionSvc.SetSecurityCode(code, enabled)
	if err != nil {
		return nil, err
	}
	logger.Info(`设置堡垒机安全码成功`, zap.Bool(`enabled`, view.Enabled))
	return view, nil
}

// BastionSetSecurityEnabled 开启/关闭安全码防护
func BastionSetSecurityEnabled(enabled bool) (*SecurityView, error) {
	view, err := BastionSvc.SetSecurityEnabled(enabled)
	if err != nil {
		return nil, err
	}
	logger.Info(`更新堡垒机安全码开关成功`, zap.Bool(`enabled`, enabled))
	return view, nil
}

// BastionCheckSecurityCode 校验安全码（供接口层使用）
func BastionCheckSecurityCode(code string) bool {
	return CheckSecurityCode(code)
}

// BastionSecurityEnabled 安全码防护是否开启
func BastionSecurityEnabled() bool { return SecurityEnabled() }

// BastionHasSecurityCode 是否已设置安全码
func BastionHasSecurityCode() bool { return HasSecurityCode() }

// BastionMarkGatePassed 标记会话已通过安全码校验
func BastionMarkGatePassed(token string) { MarkGatePassed(token) }

// BastionGateRequired 会话是否需要重新校验安全码
func BastionGateRequired(token string) bool { return GateRequired(token) }
