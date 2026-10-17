package service

import (
	"os"
	"path/filepath"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"

	storeapprepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/storeinstalled"
	storereporepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/storerepo"
)

// StoreInstalledDetail 已安装应用详情（含渲染结果与编排文件内容）
type StoreInstalledDetail struct {
	Record  *storedata.Installed `json:"record"`  // 安装记录
	Compose string               `json:"compose"` // 渲染后的编排文件内容
	Missing bool                 `json:"missing"` // 编排文件是否缺失（未生成或被删除）
	// WorkDirAbs 工作目录的绝对路径（record.work_dir 为相对路径，
	// 用于换算成文件管理路径 / 判断目录位置）
	WorkDirAbs string `json:"work_dir_abs"`
	// RepoRawURL 应用描述文件在仓库中的可点开地址（认不出时为空串）。
	// 用于手工补编排文件时跳去仓库里对照原文，避免用户自己去翻仓库。
	RepoRawURL string `json:"repo_raw_url"`
}

// ListReposByID 按 ID 查询仓库源
func (s *StoreService) ListReposByID(id uint) (*storedata.Repo, error) {
	return storereporepo.New().GetBy(&storedata.RepoQueryRequest{ID: &id})
}

// AppModel 按 ID 查询应用原始模型（供 handler 组装安装请求）
func (s *StoreService) AppModel(id uint) (*storedata.App, error) {
	return storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
}

// InstalledDetail 查询安装记录详情并读取其配置内容：
// docker 类型读取工作目录 compose.yaml；binary 类型读取 systemd 单元文件
// /etc/systemd/system/gopanel-<ident>.service（Compose 字段承载单元内容）。
func (s *StoreService) InstalledDetail(id uint) (*StoreInstalledDetail, error) {
	record, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	detail := &StoreInstalledDetail{Record: record, WorkDirAbs: absStorePath(record.WorkDir)}
	detail.RepoRawURL = s.installedRepoRawURL(record)
	if storeInstalledType(record) == StoreTypeBinary {
		data, readErr := os.ReadFile(storeBinaryUnitFile(record.Ident))
		if readErr != nil {
			detail.Missing = true
			return detail, nil
		}
		detail.Compose = string(data)
		return detail, nil
	}
	data, readErr := os.ReadFile(filepath.Join(record.WorkDir, `compose.yaml`))
	if readErr != nil {
		detail.Missing = true
		return detail, nil
	}
	detail.Compose = string(data)
	return detail, nil
}

// installedRepoRawURL 按安装记录反查应用描述文件地址（查不到返回空串，不阻断详情）
func (s *StoreService) installedRepoRawURL(record *storedata.Installed) string {
	if record == nil || record.Ident == `` || record.RepoKey == `` {
		return ``
	}
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{
		Ident:   &record.Ident,
		RepoKey: &record.RepoKey,
	})
	if err != nil || app == nil {
		return ``
	}
	return s.repoFileURL(app)
}
