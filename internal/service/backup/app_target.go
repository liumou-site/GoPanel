// app_target.go 应用备份目标：已安装应用枚举与解析。
package backup

import (
	"path/filepath"
	"strings"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// storeSvc 返回应用商店服务单例（电源操作 / 详情复用）。
func storeSvc() *storesvc.StoreService {
	return storesvc.StoreSvc
}

// ListAppTargets 列出可备份的已安装应用（备份 / 计划表单的目标下拉）。
func (s *Service) ListAppTargets() ([]*backupdata.TargetView, error) {
	rows, _, err := storeinstalledrepo.New().List(&storedata.InstalledQueryRequest{Size: 500})
	if err != nil {
		return nil, err
	}
	views := make([]*backupdata.TargetView, 0, len(rows))
	for _, m := range rows {
		views = append(views, &backupdata.TargetView{
			Id:     m.Id,
			Name:   m.Ident,
			Detail: m.AppName + ` ` + m.Version + `（` + installedTypeText(m) + `）`,
		})
	}
	return views, nil
}

// installedTypeText 安装类型展示文本。
func installedTypeText(m *storedata.Installed) string {
	if strings.Compare(m.Type, ``) == 0 {
		return `docker`
	}
	return m.Type
}

// resolveApp 按安装 ID 解析应用记录。
func (s *Service) resolveApp(id uint) (*storedata.Installed, error) {
	return storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
}

// appWorkDirAbs 应用工作目录绝对路径（记录内为相对路径）。
func appWorkDirAbs(m *storedata.Installed) string {
	abs, err := filepath.Abs(m.WorkDir)
	if err != nil {
		return m.WorkDir
	}
	return abs
}
