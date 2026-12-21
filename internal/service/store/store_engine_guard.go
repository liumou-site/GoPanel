// store_engine_guard.go 商店 Docker 应用与容器引擎的兼容性门禁 / 命令路由。
//
// Docker Compose 应用只能装到 Docker Engine API 兼容的引擎：Docker、Kiri、
// Podman、nerdctl 适配桥。LXC 是系统容器，没有 compose / 镜像 / 网络等价
// 语义，安装计划与实际执行都必须在服务端拒绝，不能只靠前端隐藏。
package service

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// kiriDNSPortHex 是 UDP 53 在 /proc/net/udp{,6} 中的十六进制写法。
const kiriDNSPortHex = `0035`

// storeDockerEngineKinds 可以运行 Docker Compose 应用的引擎类型。
var storeDockerEngineKinds = map[string]bool{
	settingsdata.KindDocker:  true,
	settingsdata.KindKiri:    true,
	settingsdata.KindPodman:  true,
	settingsdata.KindNerdctl: true,
}

// checkStoreDockerEngine 校验当前引擎是否可运行 Docker 应用。
func checkStoreDockerEngine() error {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil {
		return fmt.Errorf(`无法确定当前容器引擎，请先在「容器管理 → 引擎」选择引擎: %w`, err)
	}
	if !storeDockerEngineKinds[kind] {
		return fmt.Errorf(`当前容器引擎为 %s，不支持 Docker Compose 应用；`+
			`请切换为 Docker / Kiri / Podman / nerdctl 后再安装`, kind)
	}
	if strings.Compare(kind, settingsdata.KindKiri) == 0 {
		conflict, checkErr := kiriDNSHostPortConflictAt(`/proc`)
		if checkErr == nil && conflict {
			return fmt.Errorf(`当前容器引擎为 Kiri，但宿主机 UDP 53 已被通配地址占用；` +
				`Kiri 启动容器时需要为网络网关绑定 DNS 端口，继续安装会在「启动容器」阶段失败。` +
				`请先执行 ss -ulnp | grep ':53' 查找占用进程，改为绑定具体宿主 IP 或停止占用 53 的服务后重试`)
		}
	}
	return nil
}

// kiriDNSHostPortConflictAt 检查 /proc/net/udp 与 /proc/net/udp6 是否存在 UDP 53
// 通配监听（0.0.0.0:53 或 [::]:53）。具体 IP 的监听不与 Kiri 网关 DNS 冲突。
func kiriDNSHostPortConflictAt(procRoot string) (bool, error) {
	for _, name := range []string{`udp`, `udp6`} {
		path := filepath.Join(procRoot, `net`, name)
		file, err := os.Open(path) // #nosec G304 -- procRoot 由调用方固定为 /proc 或测试临时目录
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return false, fmt.Errorf(`读取 %s 失败: %w`, path, err)
		}
		conflict, scanErr := scanUDPWildcardPort(file, kiriDNSPortHex)
		closeErr := file.Close()
		if scanErr != nil {
			return false, scanErr
		}
		if closeErr != nil {
			return false, closeErr
		}
		if conflict {
			return true, nil
		}
	}
	return false, nil
}

// scanUDPWildcardPort 扫描 /proc/net/udp{,6} 的 local_address 列，仅把通配地址
// 视为冲突；127.0.0.53、具体网卡 IP 等监听不影响 Kiri 的网关 DNS 绑定。
func scanUDPWildcardPort(reader io.Reader, portHex string) (bool, error) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		local := fields[1]
		sep := strings.LastIndexByte(local, ':')
		if sep < 0 || !strings.EqualFold(local[sep+1:], portHex) {
			continue
		}
		if strings.Compare(strings.Trim(local[:sep], `0`), ``) == 0 {
			return true, nil
		}
	}
	return false, scanner.Err()
}

// storeDockerArgs 给 docker CLI 参数补上当前引擎端点。
//
// 商店安装直接调用 `docker compose`，不经过容器管理服务；必须显式 `--host`
// 指向面板当前选中的引擎，否则会落到宿主默认 /var/run/docker.sock，导致
// “界面显示 Kiri，应用却装到 Docker”的分裂状态。
func storeDockerArgs(args ...string) []string {
	endpoint, _, err := containersvc.ResolveEndpoint()
	if err != nil || strings.Compare(endpoint, ``) == 0 {
		return args
	}
	return append([]string{`--host`, endpoint}, args...)
}

// storeDockerArgsAt 给 docker CLI 参数指定引擎端点；端点为空时回退当前默认引擎。
func storeDockerArgsAt(endpoint string, args ...string) []string {
	endpoint = strings.TrimSpace(endpoint)
	if strings.Compare(endpoint, ``) == 0 {
		return storeDockerArgs(args...)
	}
	return append([]string{`--host`, endpoint}, args...)
}
