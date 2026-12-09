// store_port_guard.go 商店应用安装前的宿主机端口占用检查。
//
// 应用声明的宿主机端口（默认值，或安装向导里改过的值）如果已被本机进程 /
// 其它容器占用，启动阶段必然失败；安装任务在落盘与拉取镜像之前先检查并中止，
// 避免白拉镜像、留下半完成状态。
//
// 判定分两层：
//  1. 尝试在 0.0.0.0 上监听同端口（tcp / udp）：只有 EADDRINUSE 视为占用，
//     权限不足等其他错误不算（非 root 绑定 80 不应误报为冲突）；
//  2. 被占用时再看占用者是否本应用自己的容器（重装 / 修复场景）：容器名等于
//     应用标识，或以「标识-」「标识_」开头，视为自身占用并放行。
package service

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// storePortCheck 一个待检查的宿主机端口（已按 .env 变量插值、去重）。
type storePortCheck struct {
	Port     int    // 宿主机端口
	Protocol string // 协议（tcp / udp）
}

// storeHostPortBusy 宿主机端口是否已被监听（包级变量便于单测替换）。
var storeHostPortBusy = func(port int, protocol string) bool {
	address := fmt.Sprintf(`0.0.0.0:%d`, port)
	if strings.Compare(protocol, `udp`) == 0 {
		conn, err := net.ListenPacket(`udp`, address)
		if err == nil {
			_ = conn.Close()
			return false
		}
		return errors.Is(err, syscall.EADDRINUSE)
	}
	listener, err := net.Listen(`tcp`, address)
	if err == nil {
		_ = listener.Close()
		return false
	}
	return errors.Is(err, syscall.EADDRINUSE)
}

// storePortOwner 一个端口占用者的摘要。
type storePortOwner struct {
	Name string // 容器名
	Self bool   // 是否属于当前应用（重装/修复时的自身容器）
}

// storePortOwners 一次性查询全部容器的端口占用表（key=端口/协议）。
// 端口检查从「每个端口 ListContainers 一次」改为「每次检查只列一次容器」，
// 避免安装计划在声明 N 个端口时触发 N 次 Docker API。
// 包级变量便于单测替换。
var storePortOwners = func(appIdent string) map[string]storePortOwner {
	out := map[string]storePortOwner{}
	items, err := containersvc.Svc.ListContainers(``, true, ``)
	if err != nil {
		return out
	}
	for _, item := range items {
		for _, mapping := range item.Ports {
			publicPort, proto, ok := parseStorePortMapping(mapping)
			if !ok {
				continue
			}
			key := fmt.Sprintf(`%d/%s`, publicPort, proto)
			if _, exists := out[key]; exists {
				continue
			}
			out[key] = storePortOwner{Name: item.Name, Self: storeContainerBelongsToApp(item.Name, appIdent)}
		}
	}
	return out
}

// resolveStorePortChecks 解析需要检查的宿主机端口：安装向导提交端口行时只检查
// 剩余端口（用户删除的行不再参与安装）；未提交（nil，旧版请求 / 首轮预览）时
// 回退到应用声明默认值。${VAR} 按安装变量表插值，非法 / 重复条目跳过。
func resolveStorePortChecks(spec *StoreAppSpec, req *StoreApplyRequest, vars map[string]string) []storePortCheck {
	items := make([]StoreApplyPort, 0, len(req.Ports)+len(spec.Ports))
	if req.Ports != nil {
		items = append(items, req.Ports...)
	} else if spec != nil {
		for _, item := range spec.Ports {
			items = append(items, StoreApplyPort{Host: item.Host, Protocol: item.Protocol})
		}
	}
	out := make([]storePortCheck, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		host := strings.TrimSpace(RenderStoreTemplate(strings.TrimSpace(item.Host), vars))
		port, err := strconv.Atoi(host)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(item.Protocol))
		if strings.Compare(protocol, `udp`) != 0 {
			protocol = `tcp`
		}
		key := fmt.Sprintf(`%d/%s`, port, protocol)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, storePortCheck{Port: port, Protocol: protocol})
	}
	return out
}

// storePortConflicts 返回被其它进程 / 容器占用的端口描述（已排除本应用自身容器）。
func storePortConflicts(appIdent string, checks []storePortCheck) []string {
	busy := make([]storePortCheck, 0, len(checks))
	for _, check := range checks {
		if storeHostPortBusy(check.Port, check.Protocol) {
			busy = append(busy, check)
		}
	}
	if len(busy) == 0 {
		return nil
	}
	owners := storePortOwners(appIdent)
	out := make([]string, 0, len(busy))
	for _, check := range busy {
		owner, found := owners[fmt.Sprintf(`%d/%s`, check.Port, check.Protocol)]
		if found && owner.Self {
			continue
		}
		if found && strings.Compare(owner.Name, ``) != 0 {
			out = append(out, fmt.Sprintf(`端口 %d/%s 已被容器 %s 占用`, check.Port, check.Protocol, owner.Name))
			continue
		}
		out = append(out, fmt.Sprintf(`端口 %d/%s 已被宿主机进程占用`, check.Port, check.Protocol))
	}
	return out
}

// storePortConflictWarnings 端口冲突的统一提示文案（安装计划告警用）。
func storePortConflictWarnings(conflicts []string) []string {
	out := make([]string, 0, len(conflicts))
	for _, conflict := range conflicts {
		out = append(out, conflict+`；请修改安装端口或先停止占用该端口的服务`)
	}
	return out
}

// parseStorePortMapping 解析容器端口摘要「宿主端口:容器端口/协议」。
// 兼容带监听地址的形态（取倒数第二段为宿主端口）。
func parseStorePortMapping(raw string) (int, string, bool) {
	text := strings.TrimSpace(raw)
	protocol := `tcp`
	if index := strings.LastIndex(text, `/`); index >= 0 {
		protocol = text[index+1:]
		text = text[:index]
	}
	parts := strings.Split(text, `:`)
	if len(parts) < 2 {
		return 0, ``, false
	}
	publicPort, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-2]))
	if err != nil {
		return 0, ``, false
	}
	return publicPort, protocol, true
}

// storeContainerBelongsToApp 容器名是否属于指定应用（重装时自身容器占用端口）。
func storeContainerBelongsToApp(name, appIdent string) bool {
	name = strings.TrimPrefix(strings.TrimSpace(name), `/`)
	appIdent = strings.TrimSpace(appIdent)
	if strings.Compare(name, ``) == 0 || strings.Compare(appIdent, ``) == 0 {
		return false
	}
	return strings.Compare(name, appIdent) == 0 ||
		strings.HasPrefix(name, appIdent+`-`) ||
		strings.HasPrefix(name, appIdent+`_`)
}
