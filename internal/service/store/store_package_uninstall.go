// store_package_uninstall.go 原生包应用的卸载链路。
// 先 systemctl disable --now 停服，再用 dpkg -r / rpm -e 卸载软件包；
// 包自带 unit 与配置文件由包管理器处理，面板不删除系统单元文件。
package service

import (
	"context"
	"fmt"
	"os"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// storeInstalledPackage 从已安装记录对应的应用描述读取原生包信息。
func storeInstalledPackage(installed *storedata.Installed) (*StorePackage, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident})
	if err != nil {
		return nil, err
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, err
	}
	if spec.Package == nil {
		return nil, fmt.Errorf(`应用 %s 未声明 [package] 段`, installed.Ident)
	}
	return spec.Package, nil
}

// uninstallStorePackage 卸载原生包应用（Execute=false 只返回动作预览）。
func (s *StoreService) uninstallStorePackage(installed *storedata.Installed, p *storedata.UninstallParams) (*StoreUninstallResult, error) {
	rel := gatherStoreUninstallRelated(installed.Ident)
	rel.databases = resolveStoreInstalledDBLinks(installed)
	res := &StoreUninstallResult{
		Sites: rel.siteNames(), Upstreams: rel.upstreamNames(),
		Nodes: rel.nodeNames(), Databases: rel.databases,
	}
	pkg, err := storeInstalledPackage(installed)
	if err != nil {
		return nil, err
	}
	unit := storePackageUnit(pkg.Service)
	format := storeInstalledPackageFormat(pkg)
	argv := storePackageUninstallArgs(format, pkg.Name)
	if !p.Execute {
		steps := []string{
			fmt.Sprintf(`systemctl disable --now %s（停服并取消开机自启）`, unit),
			`卸载软件包：` + strings.Join(argv, ` `),
		}
		if p.RemoveDir {
			steps = append(steps, `删除应用安装目录：`+installed.WorkDir)
		}
		res.Logs = strings.Join(steps, "\n")
		return res, nil
	}
	logs, err := storeBinaryStopDisable(unit)
	if err != nil {
		_ = storeinstalledrepo.New().UpdateStatus(p.ID, `failed`, logs)
		logger.Error(`卸载原生包应用停服失败`,
			zap.String(`ident`, installed.Ident), zap.String(`unit`, unit), zap.Error(err))
		res.Logs = logs
		return res, err
	}
	if err := storePackageRun(context.TODO(), nil, argv); err != nil {
		// 无 Runner 时命令输出由 gcsexec 捕获，错误里已含截断输出
		_ = storeinstalledrepo.New().UpdateStatus(p.ID, `failed`, err.Error())
		res.Logs = joinStoreLogs(logs, err.Error())
		return res, err
	}
	logs = joinStoreLogs(logs, fmt.Sprintf(`已卸载软件包 %s`, pkg.Name))
	if p.RemoveDir {
		if !util.WithinPanelWorkDir(installed.WorkDir) {
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录 %s 不在面板工作目录内，已保留`, installed.WorkDir))
		} else if err := os.RemoveAll(installed.WorkDir); err != nil {
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录删除失败：%v（可手工清理 %s）`, err, installed.WorkDir))
		}
	}
	if err := storeinstalledrepo.New().Delete(p.ID); err != nil {
		logger.Warn(`卸载成功但删除安装记录失败`, zap.Uint(`id`, p.ID), zap.String(`ident`, installed.Ident), zap.Error(err))
	}
	logger.Info(`卸载原生包应用成功`, zap.String(`ident`, installed.Ident), zap.String(`unit`, unit))
	res.Logs = logs
	return res, nil
}

// storeInstalledPackageFormat 按声明顺序取本机首个可用的包格式（与安装时同口径）。
func storeInstalledPackageFormat(pkg *StorePackage) string {
	format, err := storePackageSelectFormat(pkg.Types)
	if err != nil {
		return PackageFormatDeb
	}
	return format
}
