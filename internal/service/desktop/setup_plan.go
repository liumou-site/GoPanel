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

// osRelease 解析 /etc/os-release 的关键字段（仅取判定所需的三项）。
type osRelease struct {
	ID     string
	IDLike []string
	Name   string
}

// parseOSRelease 读取并解析 /etc/os-release。
//
// 不依赖第三方库：该文件格式稳定（shell 风格 KEY=VALUE），且演示环境多为
// Debian/Ubuntu，解析失败（如非 Linux / 无该文件）直接当作「不支持」处理。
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
		case strings.HasPrefix(line, `ID_LIKE=`):
			out.IDLike = strings.Fields(unquote(strings.TrimPrefix(line, `ID_LIKE=`)))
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

// isDebianFamily 是否为 Debian / Ubuntu 系（含衍生版，如 Linux Mint 的 ID_LIKE=ubuntu）。
func (r osRelease) isDebianFamily() bool {
	if r.ID == `debian` || r.ID == `ubuntu` {
		return true
	}
	for _, like := range r.IDLike {
		if like == `debian` || like == `ubuntu` {
			return true
		}
	}
	return false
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
	if plan.OSName == `` {
		plan.OSName = rel.ID
	}
	plan.OSFamily = rel.ID

	root := os.Geteuid() == 0
	plan.Root = root
	aptOK := lookPathOK(`apt-get`)
	plan.Supported = rel.isDebianFamily() && aptOK && root
	if !plan.Supported {
		switch {
		case !root:
			plan.Reason = `快捷配置需要面板以 root 权限运行`
		case !rel.isDebianFamily():
			plan.Reason = `快捷配置目前仅支持 Debian / Ubuntu 及其衍生版（检测到 ` + plan.OSFamily + `）`
		default:
			plan.Reason = `未检测到 apt-get，快捷配置不可用`
		}
	}

	plan.ConfigFile = currentConfigFile()

	// 组件清单：命令文本来自 desktopSetupCmds（单一事实来源），已装状态来自探测。
	cmds := desktopSetupCmds()
	comp := func(key, label, desc string, installed bool, weight int) desktopdata.SetupComponent {
		c := desktopdata.SetupComponent{
			Key:         key,
			Label:       label,
			Required:    true,
			Installed:   installed,
			Description: desc,
			WeightMB:    weight,
		}
		for _, cmd := range cmds {
			if cmd.Key == key {
				c.Commands = append(c.Commands, cmd.Display)
			}
		}
		return c
	}
	plan.Components = []desktopdata.SetupComponent{
		comp(`x11_desktop`, `X11 图形桌面`, `提供可被远程接管的图形会话（xorg + lightdm + xfce4）`, x11DesktopInstalled(), 700),
		comp(`x11vnc`, `x11vnc 采集端`, `把桌面会话采集成 VNC 流，供 guacd 转发`, x11vncAvailable(), 0),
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
		`将安装完整的 X11 桌面环境（约数百 MB），并启用 lightdm 显示管理器（set-default graphical.target）。`,
		`该操作会新增图形会话，可能与现存的 TTY / 图形会话相互影响，建议在维护窗口执行。`,
	)
	if !guacdReady(opt.GuacdAddr) {
		plan.Warnings = append(plan.Warnings,
			`未检测到 guacd 网关（宿主机无 guacd 二进制，`+opt.GuacdAddr+` 也无监听）：请先到「应用商店」安装 guacd 应用（远程桌面网关），快捷配置只负责桌面与 x11vnc。`)
	}
	return plan
}
