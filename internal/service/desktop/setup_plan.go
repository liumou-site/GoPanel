// setup_plan.go 一键配置预检：发行版判定、组件已装状态与命令清单。
//
// 只做「读」与短超时命令（LookPath / guacd -v），任何重活都推迟到
// POST /desktop/setup 创建的后台任务里执行；本文件的结果直接喂给确认弹窗。
package desktop

import (
	"bufio"
	"os"
	"os/exec"
	"strings"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// osRelease 解析 /etc/os-release 的关键字段（仅取展示所需的两项；支持判定
// 走 hasAnyPackageManager 的包管理器探测，不再依赖发行版词表）。
type osRelease struct {
	ID   string
	Name string
}

// parseOSRelease 读取并解析 /etc/os-release。
//
// 不依赖第三方库：该文件格式稳定（shell 风格 KEY=VALUE），解析失败（如非
// Linux / 无该文件）时字段为空，由展示层兜底（OSName 回退 ID）。
func parseOSRelease() osRelease {
	out := osRelease{}
	// #nosec G304 -- 固定系统文件路径
	f, err := os.Open(`/etc/os-release`)
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, `ID=`):
			out.ID = unquote(strings.TrimPrefix(line, `ID=`))
		case strings.HasPrefix(line, `PRETTY_NAME=`):
			out.Name = unquote(strings.TrimPrefix(line, `PRETTY_NAME=`))
		}
	}
	return out
}

// unquote 去掉 shell 风格的值引号与首尾空白。
func unquote(s string) string {
	s = strings.TrimSpace(s)
	return strings.Trim(s, `"`)
}

// setupPackageManagerOrder 适配脚本支持的包管理器探测顺序（apt / dnf / yum /
// zypper / pacman，与脚本 detect_family 的兜底顺序一致）。
var setupPackageManagerOrder = []string{`apt-get`, `dnf`, `yum`, `zypper`, `pacman`}

// firstPackageManager 返回本机可用的包管理器（按 setupPackageManagerOrder
// 探测；全都没有时返回空串）。hasAnyPackageManager 与无头补救的安装命令
// 选择共用这份顺序。
func firstPackageManager() string {
	for _, pm := range setupPackageManagerOrder {
		if lookPathOK(pm) {
			return pm
		}
	}
	return ``
}

// hasAnyPackageManager 是否存在适配脚本支持的包管理器。与脚本 detect_family
// 的兜底判定一致：发行版认不出时同样按可用包管理器落到正确分支，因此预检
// 只看「有没有可用的包管理器」，不维护第二份发行版词表。
func hasAnyPackageManager() bool {
	return strings.Compare(firstPackageManager(), ``) != 0
}

// lookPathOK 判断命令是否在 PATH 中（exec.LookPath 返回双值，封装便于布尔使用）。
func lookPathOK(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// x11DesktopInstalled 判断 X11 桌面是否已就绪：X 服务与显示管理器同时存在。
func x11DesktopInstalled() bool {
	return lookPathOK(`Xorg`) && lookPathOK(`lightdm`)
}

// storeIdentGuacd 商店 guacd 应用标识（前端据此跳转应用商店安装页）。
const storeIdentGuacd = `guacd`

// SetupPlanNow 生成一键配置预检计划（GET /desktop/setup/plan 的业务实现）。
func SetupPlanNow(_ desktopdata.SetupRequest) *desktopdata.SetupPlan {
	plan := &desktopdata.SetupPlan{}
	opt := currentOptions()
	rel := parseOSRelease()
	plan.OSName = rel.Name
	if strings.Compare(plan.OSName, ``) == 0 {
		plan.OSName = rel.ID
	}
	plan.OSFamily = rel.ID

	root := os.Geteuid() == 0
	plan.Root = root
	pmOK := hasAnyPackageManager()
	bashOK := lookPathOK(`bash`)
	plan.Supported = root && pmOK && bashOK
	if !plan.Supported {
		switch {
		case !root:
			plan.Reason = `快捷配置需要面板以 root 权限运行`
		case !pmOK:
			plan.Reason = `未识别出可用的包管理器（支持 apt-get / dnf / yum / zypper / pacman），无法执行桌面适配脚本`
		default:
			plan.Reason = `未检测到 bash，无法执行桌面适配脚本`
		}
	}

	plan.ConfigFile = currentConfigFile()

	// 组件清单：命令文本来自适配脚本调用口径（setup_cmd.go 单一事实来源），
	// 已装状态来自探测。桌面与采集端由同一条脚本一并安装，命令展示一致。
	comp := func(key, label, desc string, installed bool, weight int) desktopdata.SetupComponent {
		return desktopdata.SetupComponent{
			Key:         key,
			Label:       label,
			Required:    true,
			Installed:   installed,
			Description: desc,
			Commands:    []string{desktopSetupScriptDisplay},
			WeightMB:    weight,
		}
	}
	plan.Components = []desktopdata.SetupComponent{
		comp(`x11_desktop`, `X11 图形桌面`, `提供可被远程接管的图形会话（xorg + lightdm + xfce4）`, x11DesktopInstalled(), 700),
		comp(`x11vnc`, `x11vnc 采集端`, `把桌面会话采集成 VNC 流，供 guacd 转发（由适配脚本一并安装）`, x11vncAvailable(), 0),
		{
			Key:         `guacd`,
			Label:       `guacd 网关`,
			Required:    true,
			Installed:   guacdReady(opt.GuacdAddr),
			Description: `Apache Guacamole 协议桥（需 ≥ 1.5.0）；由「应用商店」的 guacd 应用提供，宿主机二进制或网关地址监听均视为已满足`,
			StoreIdent:  storeIdentGuacd,
		},
	}
	// commands 归一化为空数组而非 null：guacd 等商店组件没有安装命令，
	// Go 的 nil 切片会序列化成 null，前端 `commands.join` 直接抛 TypeError
	for i := range plan.Components {
		if plan.Components[i].Commands == nil {
			plan.Components[i].Commands = []string{}
		}
	}

	// 风险提示（确认弹窗醒目展示）。
	plan.Warnings = append(plan.Warnings,
		`将执行面板内嵌的桌面适配脚本（多发行版自适应、幂等可重复），安装完整 X11 桌面环境（约数百 MB，含中文字体）；随后由面板启用 lightdm 显示管理器（set-default graphical.target）。`,
		`该操作会新增图形会话，可能与现存的 TTY / 图形会话相互影响，建议在维护窗口执行。`,
	)
	if !guacdReady(opt.GuacdAddr) {
		plan.Warnings = append(plan.Warnings,
			`未检测到 guacd 网关（宿主机无 guacd 二进制，`+opt.GuacdAddr+` 也无监听）：请先到「应用商店」安装 guacd 应用（远程桌面网关），快捷配置只负责桌面与 x11vnc。`)
	}
	return plan
}
