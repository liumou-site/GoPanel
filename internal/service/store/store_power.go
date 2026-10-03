// store_power.go 已安装应用的操作类命令：电源操作（启动 / 停止 / 重启）与
// 容器日志读取。全部经 docker compose CLI 在应用工作目录执行，与安装 /
// 卸载路径一致，不执行应用脚本。运行状态探测见 store_runtime.go。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	storeinstalledrepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// storeLogsTimeout 应用日志读取超时（秒）；日志只读末尾 N 行，取短超时即可
const storeLogsTimeout = 30

// storeLogsMaxBytes 日志接口返回上限（保留末尾，256KB）
const storeLogsMaxBytes = 256 << 10

// storePowerActions 电源操作 → docker compose 子命令（start 用 up -d：
// 容器被 down 掉后 start 无容器可启，up -d 可同时覆盖「重建并启动」场景）
var storePowerActions = map[string][]string{
	`start`:   {`up`, `-d`},
	`stop`:    {`stop`},
	`restart`: {`restart`},
}

// StoreLogs 读取应用容器日志：docker compose logs --tail N --no-color，
// 输出自带服务名前缀便于区分来源。与电源操作一致在工作目录执行。
func (s *StoreService) StoreLogs(id uint, tail int) (string, error) {
	if tail <= 0 || tail > 1000 {
		tail = 200
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, berrors.ErrInvalidInput
	}
	logs, err := runStoreCompose(storeLogsTimeout, installed.WorkDir,
		`logs`, `--no-color`, `--tail`, strconv.Itoa(tail))
	if err != nil {
		logger.Warn(`读取商店应用日志失败`,
			zap.String(`ident`, installed.Ident),
			zap.Int(`tail`, tail),
			zap.Error(err),
		)
		return ``, composeErrWithOutput(err, logs)
	}
	// 超长只保留末尾（报错与近期日志通常在尾部）
	if len(logs) > storeLogsMaxBytes {
		logs = `…（日志过长，仅显示末尾）` + logs[len(logs)-storeLogsMaxBytes:]
	}
	return logs, nil
}

// PowerStore 电源操作：start=up -d（启动 / 重建并启动）、stop=停止、restart=重启。
// 与卸载一致由面板原生执行 docker compose，不执行应用脚本。返回命令输出。
func (s *StoreService) PowerStore(id uint, action string) (string, error) {
	args, ok := storePowerActions[action]
	if !ok {
		return ``, fmt.Errorf(`不支持的操作: %s（可选 start / stop / restart）`, action)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, berrors.ErrInvalidInput
	}
	logs, err := runStoreCompose(storeComposeTimeout, installed.WorkDir, args...)
	if err != nil {
		logs = joinStoreLogs(logs)
		logger.Warn(`商店应用电源操作失败`,
			zap.String(`ident`, installed.Ident),
			zap.String(`action`, action),
			zap.String(`output`, truncateStoreOutput(logs)),
			zap.Error(err),
		)
		return logs, composeErrWithOutput(err, logs)
	}
	logger.Info(`商店应用电源操作成功`,
		zap.String(`ident`, installed.Ident),
		zap.String(`action`, action),
		zap.String(`output`, truncateStoreOutput(logs)),
	)
	return logs, nil
}
