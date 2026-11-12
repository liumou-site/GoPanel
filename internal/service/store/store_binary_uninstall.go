// store_binary_uninstall.go 二进制类型应用（type = binary）的卸载链路。
// 停服并取消开机自启（systemctl disable --now）→ daemon-reload →
// 删除软链接（按应用描述 [binary] symlink 声明）→ 删除单元文件 →
// 按 RemoveDir 删除应用目录 → 删除安装记录。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// storeBinaryRemoveLink 按应用描述删除软链接（卸载清理；unit 停服后执行）。
// 链接目标为 /usr/local/bin/<二进制 basename>，且必须指向应用工作目录内的
// 可执行文件才删除——避免误删用户自己的同名命令。
func storeBinaryRemoveLink(workDir, binaryPath string) {
	if _, err := os.Stat(storeBinaryBinLink); err != nil {
		return
	}
	target := filepath.Join(storeBinaryBinLink, filepath.Base(binaryPath))
	link, err := os.Readlink(target)
	if err != nil {
		return
	}
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return
	}
	if filepath.IsAbs(link) && strings.HasPrefix(filepath.Clean(link), filepath.Clean(abs)) {
		_ = os.Remove(target)
	}
}

// storeInstalledType 判断已安装记录的应用类型：优先查应用描述（Type 列），
// 历史安装记录（Type 列缺失）按 systemd 单元是否存在推断——有 gopanel-*
// 单元文件视为 binary，否则视为 docker。
func storeInstalledType(installed *storedata.Installed) string {
	// 多类型应用安装时已固化所选类型；旧记录为空时回退应用主类型 / 单元文件存在性
	if installed.Type != `` {
		return installed.Type
	}
	if app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident}); err == nil && app.Type != `` {
		return app.Type
	}
	if _, err := os.Stat(storeBinaryUnitFile(installed.Ident)); err == nil {
		return StoreTypeBinary
	}
	return StoreTypeDocker
}

// uninstallStoreBinary 卸载二进制类型应用（详见文件头注释）。
// Execute=false 时只返回动作预览与关联资源清单。
// 失败时记录状态置 failed 供重试；成功时删除安装记录。
func (s *StoreService) uninstallStoreBinary(installed *storedata.Installed, p *storedata.UninstallParams) (*StoreUninstallResult, error) {
	rel := gatherStoreUninstallRelated(installed.Ident)
	rel.databases = storedata.ParseInstalledDBLinks(installed.Databases)
	res := &StoreUninstallResult{
		Sites:     rel.siteNames(),
		Upstreams: rel.upstreamNames(),
		Nodes:     rel.nodeNames(),
		Databases: rel.databases,
	}
	unit := safeStoreUnitName(installed.Ident)
	// 软链接信息来自应用描述（[binary] symlink 声明）
	symlink := false
	if app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident}); err == nil {
		if spec, err := ParseStoreApp([]byte(app.Spec)); err == nil && spec.Binary != nil {
			symlink = spec.Binary.Symlink
		}
	}
	if !p.Execute {
		steps := []string{
			fmt.Sprintf(`systemctl disable --now %s（停服并取消开机自启）`, unit),
			`删除 systemd 单元文件：` + storeBinaryUnitFile(installed.Ident) + ` 并 daemon-reload`,
		}
		if symlink {
			steps = append(steps, `删除 /usr/local/bin 下的软链接`)
		}
		if p.RemoveDir {
			steps = append(steps, `删除应用安装目录：`+installed.WorkDir)
		}
		res.Logs = strings.Join(steps, "\n")
		return res, nil
	}
	logs, err := storeBinaryStopDisable(unit)
	if err != nil {
		if statusErr := storeinstalledrepo.New().UpdateStatus(p.ID, `failed`, logs); statusErr != nil {
			logger.Warn(`写入卸载失败状态失败`, zap.Uint(`id`, p.ID), zap.String(`ident`, installed.Ident), zap.Error(statusErr))
		}
		logger.Error(`卸载二进制商店应用失败`,
			zap.String(`ident`, installed.Ident), zap.String(`unit`, unit), zap.Error(err))
		res.Logs = logs
		return res, err
	}
	// 停服成功后清理：单元文件、软链接、daemon-reload（单项失败仅记日志）
	if symlink {
		if app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &installed.Ident}); err == nil {
			if spec, err := ParseStoreApp([]byte(app.Spec)); err == nil && spec.Binary != nil {
				storeBinaryRemoveLink(installed.WorkDir, spec.Binary.BinaryPath)
			}
		}
	}
	if err := os.Remove(storeBinaryUnitFile(installed.Ident)); err != nil && !os.IsNotExist(err) {
		logger.Warn(`删除单元文件失败`, zap.String(`unit`, unit), zap.Error(err))
	} else {
		if _, err := storeSystemctl(`daemon-reload`); err != nil {
			logger.Warn(`卸载后 daemon-reload 失败`, zap.Error(err))
		}
	}
	if p.RemoveDir {
		if !util.WithinPanelWorkDir(installed.WorkDir) {
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录 %s 不在面板工作目录内，已保留`, installed.WorkDir))
		} else if err := os.RemoveAll(installed.WorkDir); err != nil {
			logs = joinStoreLogs(logs, fmt.Sprintf(`应用目录删除失败：%v（可手工清理 %s）`, err, installed.WorkDir))
		} else {
			logs = joinStoreLogs(logs, fmt.Sprintf(`已删除应用目录 %s`, installed.WorkDir))
		}
	}
	if err := storeinstalledrepo.New().Delete(p.ID); err != nil {
		logger.Warn(`卸载成功但删除安装记录失败`, zap.Uint(`id`, p.ID), zap.String(`ident`, installed.Ident), zap.Error(err))
	}
	logger.Info(`卸载二进制商店应用成功`, zap.String(`ident`, installed.Ident), zap.String(`unit`, unit))
	res.Logs = logs
	return res, nil
}
