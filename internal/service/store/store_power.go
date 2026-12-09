// store_power.go 已安装应用的操作类命令：电源操作（启动 / 停止 / 重启）与
// 容器日志读取。全部经 docker compose CLI 在应用工作目录执行，与安装 /
// 卸载路径一致，不执行应用脚本。运行状态探测见 store_runtime.go。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// storeLogsTimeout 应用日志读取超时（秒）；日志只读末尾 N 行，取短超时即可
const storeLogsTimeout = 30

// storeLogsMaxBytes 日志接口返回上限（保留末尾，256KB）
const storeLogsMaxBytes = 256 << 10

// storeLogSinceOptions 日志时间范围筛选的白名单（docker compose logs --since 取值，
// 参考 1Panel 容器日志的 fetch 选项）：all=不筛选，其余为 Go 时长格式
var storeLogSinceOptions = map[string]string{
	`all`: ``,
	`24h`: `24h`,
	`4h`:  `4h`,
	`1h`:  `1h`,
	`10m`: `10m`,
}

// storePowerActions 电源操作 → docker compose 子命令（start 用 up -d：
// 容器被 down 掉后 start 无容器可启，up -d 可同时覆盖「重建并启动」场景）
var storePowerActions = map[string][]string{
	`start`:   {`up`, `-d`},
	`stop`:    {`stop`},
	`restart`: {`restart`},
}

// StoreLogs 读取应用日志：docker 类型走 docker compose logs，binary 类型走
// journalctl -u（systemd 服务日志）。since 取值见 storeLogSinceOptions
// （all=全部），非白名单值回退 all；timestamps 追加时间戳列。
func (s *StoreService) StoreLogs(id uint, tail int, since string, timestamps bool) (string, error) {
	if tail <= 0 || tail > 1000 {
		tail = 200
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	if strings.Compare(storeInstalledType(installed), StoreTypeBinary) == 0 {
		return storeJournalctl(safeStoreUnitName(installed.Ident), tail, since, timestamps)
	}
	if strings.Compare(storeInstalledType(installed), StoreTypePackage) == 0 {
		meta := storePackageReadMeta(installed.WorkDir)
		return storeJournalctl(storePackageUnit(meta.Service), tail, since, timestamps)
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, berrors.ErrInvalidInput
	}
	args := []string{`logs`, `--no-color`, `--tail`, strconv.Itoa(tail)}
	if sinceValue, ok := storeLogSinceOptions[strings.TrimSpace(since)]; ok && strings.Compare(sinceValue, ``) != 0 {
		args = append(args, `--since`, sinceValue)
	}
	if timestamps {
		args = append(args, `--timestamps`)
	}
	logs, err := runStoreCompose(storeLogsTimeout, installed.WorkDir, args...)
	if err != nil {
		logger.Warn(`读取商店应用日志失败`,
			zap.String(`ident`, installed.Ident),
			zap.Int(`tail`, tail),
			zap.String(`since`, since),
			zap.Bool(`timestamps`, timestamps),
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

// PowerStore 电源操作：start=启动 / stop=停止 / restart=重启。
// docker 类型走 docker compose（up -d / stop / restart），binary 类型走
// systemctl（start / stop / restart）。与卸载一致由面板原生执行，不执行应用
// 脚本。返回命令输出。
func (s *StoreService) PowerStore(id uint, action string) (string, error) {
	args, ok := storePowerActions[action]
	if !ok {
		return ``, fmt.Errorf(`不支持的操作: %s（可选 start / stop / restart）`, action)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	// 二进制应用：systemd 电源操作（start / stop / restart 与 compose 同语义，
	// 直接复用动作名作 systemctl 子命令）
	unit := safeStoreUnitName(installed.Ident)
	if strings.Compare(storeInstalledType(installed), StoreTypePackage) == 0 {
		unit = storePackageUnit(storePackageReadMeta(installed.WorkDir).Service)
	}
	if strings.Compare(storeInstalledType(installed), StoreTypeBinary) == 0 || strings.Compare(storeInstalledType(installed), StoreTypePackage) == 0 {
		out, err := storeSystemctl(action, unit)
		if err != nil {
			logger.Warn(`商店应用电源操作失败`,
				zap.String(`ident`, installed.Ident),
				zap.String(`action`, action),
				zap.String(`output`, truncateStoreOutput(out)),
				zap.Error(err),
			)
			return out, err
		}
		logger.Info(`商店应用电源操作成功`,
			zap.String(`ident`, installed.Ident),
			zap.String(`action`, action),
			zap.String(`output`, truncateStoreOutput(out)),
		)
		return out, nil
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
