// store_env_edit.go 已安装应用的变量文件（.env）读取与编辑。
//
// 二进制类型应用由 systemd 管理，面板统一把变量落盘为工作目录下的 .env，
// 单元配置渲染时自动注入 EnvironmentFile=-<workdir>/.env（见
// storeBinaryRenderUnit）——服务启动前由 systemd 加载变量文件。编辑保存后
// 若服务处于运行中，面板自动 systemctl restart 使新变量对进程生效
// （systemd 只在进程启动时读取 EnvironmentFile）。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// storeEnvFilePath 返回安装记录的变量文件路径（记录里未持久化时按工作目录推导）
func storeEnvFilePath(installed *storedata.Installed) string {
	if strings.Compare(strings.TrimSpace(installed.EnvFile), ``) != 0 {
		return installed.EnvFile
	}
	return filepath.Join(installed.WorkDir, envfile.FileName)
}

// InstalledEnv 已安装应用变量文件（供前端编辑弹窗展示）
type InstalledEnv struct {
	Type    string `json:"type"`     // 安装类型（docker / binary）
	EnvFile string `json:"env_file"` // 变量文件绝对路径
	Content string `json:"content"`  // 当前文件内容（KEY=VALUE 行）
	Service string `json:"service"`  // systemd 服务名（binary 应用；docker 为空）
	Active  bool   `json:"active"`   // 服务是否运行中（binary 应用；docker 恒 false）
	Example string `json:"example"`  // 变量模板（.env.example）内容，供编辑参考
}

// InstalledEnvForm 变量文件编辑表单
type InstalledEnvForm struct {
	Content string `json:"content"` // 变量文件内容（KEY=VALUE 行）
}

// ReadInstalledEnv 读取已安装应用的变量文件（binary 应用同时返回服务与运行状态）
func (s *StoreService) ReadInstalledEnv(id uint) (*InstalledEnv, error) {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	typ := storeInstalledType(installed)
	envPath := storeEnvFilePath(installed)
	content, err := envfile.Read(envPath)
	if err != nil {
		// 变量文件尚未落盘（旧版本安装）时按空文件返回，编辑保存会创建
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf(`读取变量文件失败: %w`, err)
		}
		content = ``
	}
	result := &InstalledEnv{Type: typ, EnvFile: envPath, Content: content}
	if strings.Compare(typ, StoreTypeBinary) == 0 || strings.Compare(typ, StoreTypePackage) == 0 {
		unit := safeStoreUnitName(installed.Ident)
		if strings.Compare(typ, StoreTypePackage) == 0 {
			unit = storePackageUnit(storePackageReadMeta(installed.WorkDir).Service)
		}
		if _, err := os.Stat(filepath.Join(storeBinaryUnitDir, unit)); err == nil {
			result.Service = unit
			result.Active = strings.Compare(storeSystemdActive(unit), `running`) == 0
		}
		// 变量模板存在时一并返回（安装时写了 .env.example），供编辑参考。
		// 原生包应用的 .env 不会被包自带单元加载，仅作记录。
		if example, err := envfile.Read(filepath.Join(installed.WorkDir, envfile.ExampleFileName)); err == nil {
			result.Example = example
		}
	}
	return result, nil
}

// SaveInstalledEnv 校验并保存已安装应用的变量文件；binary 应用服务运行中时
// 自动重启使新变量生效，同时把记录里的 Vars 快照同步为编辑后的键值
// （详情页与升级预览以记录为准，避免双份数据不一致）。
func (s *StoreService) SaveInstalledEnv(id uint, content string) error {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	if err := envfile.Validate(content); err != nil {
		return fmt.Errorf(`%w: %s`, berrors.ErrInvalidInput, err)
	}
	envPath := storeEnvFilePath(installed)
	dir := filepath.Dir(envPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf(`创建变量文件目录失败: %w`, err)
	}
	// #nosec G306 -- 变量文件可能包含敏感配置，按应用目录权限 0640 落盘
	if err := os.WriteFile(envPath, []byte(content), 0o640); err != nil {
		return fmt.Errorf(`写入变量文件失败: %w`, err)
	}
	typ := storeInstalledType(installed)
	if strings.Compare(typ, StoreTypeBinary) == 0 && strings.Compare(storeSystemdActive(safeStoreUnitName(installed.Ident)), `running`) == 0 {
		if _, err := storeSystemctl(`restart`, installed.Ident); err != nil {
			return fmt.Errorf(`变量已保存但服务重启失败: %v`, err)
		}
	}
	// 同步记录 Vars 快照（KEY=VALUE 行，注释与空行不进入快照）
	entries := envfile.Parse(content)
	pairs := make([]string, 0, len(entries))
	for _, item := range entries {
		if strings.Compare(item.Key, ``) != 0 {
			pairs = append(pairs, envfile.Format(item.Key, item.Value))
		}
	}
	installed.Vars = strings.Join(pairs, "\n")
	if strings.HasPrefix(installed.Status, `installed`) {
		installed.Status = `installed:edited`
	}
	installed.Updated = util.ToUint(time.Now().Unix())
	_ = storeinstalledrepo.New().Upsert(installed)
	return nil
}
