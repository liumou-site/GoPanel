package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"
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
	if strings.Compare(storeInstalledType(record), StoreTypeBinary) == 0 {
		data, readErr := os.ReadFile(storeBinaryUnitFile(record.Ident))
		if readErr != nil {
			detail.Missing = true
			return detail, nil
		}
		detail.Compose = string(data)
		return detail, nil
	}
	if strings.Compare(storeInstalledType(record), StoreTypePackage) == 0 {
		meta := storePackageReadMeta(record.WorkDir)
		detail.Compose = fmt.Sprintf("# 原生包应用\n# 包名：%s\n# 格式：%s\n# 服务：%s（由安装包自带，面板不管理单元文件）\n",
			meta.Name, meta.Format, storePackageUnit(meta.Service))
		for _, dir := range []string{`/etc/systemd/system`, `/lib/systemd/system`, `/usr/lib/systemd/system`} {
			// #nosec G304 -- 单元名来自 [package].service 安全字符校验，目录为固定 systemd 路径
			data, readErr := os.ReadFile(filepath.Join(dir, storePackageUnit(meta.Service)))
			if readErr == nil {
				detail.Compose += "\n" + string(data)
				break
			}
		}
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
	if record == nil || strings.Compare(record.Ident, ``) == 0 || strings.Compare(record.RepoKey, ``) == 0 {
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
