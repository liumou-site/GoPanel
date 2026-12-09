// group_resolve.go 外部清单（ssh_config/inventory）边界的分组名 ↔ UUID 解析。
//
// 外部格式只认分组名（标准 SSH 配置无 uuid），面板内部按 group_uuid 关联：
//   - 导入：按名称解析分组，缺失则创建，取其 uuid；
//   - 导出：按 uuid 解析分组名写入外部文件；组已删除时按无组处理。
package bastion

import (
	"strings"

	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// ensureGroupUuidByName 按名称解析分组UUID，不存在则创建（导入边界）。
func ensureGroupUuidByName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.Compare(name, ``) == 0 {
		return ``, nil
	}
	g, err := sshhrepo.New().GroupFindByName(name)
	if err == nil {
		return g.Uuid, nil
	}
	if err != berrors.ErrNotFound {
		return ``, err
	}
	created, err := sshhrepo.New().GroupCreate(name)
	if err != nil {
		return ``, err
	}
	return created.Uuid, nil
}

// groupNameByUuid 按uuid解析分组名（导出边界）；组已删除按无组处理。
func groupNameByUuid(uuid string) (string, error) {
	if strings.Compare(uuid, ``) == 0 {
		return ``, nil
	}
	g, err := sshhrepo.New().GroupFindByUuid(uuid)
	if err == nil {
		return g.Name, nil
	}
	if err == berrors.ErrNotFound {
		return ``, nil
	}
	return ``, err
}
