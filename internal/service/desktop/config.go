// config.go [desktop] 连接参数的读取、校验与保存。
//
// 端口/地址不再写死：用户可在面板里改采集端口（例如 5900 被系统远程桌面
// x0vncserver 占用时改成 5901）、guacd 地址与 guacd 视角采集地址。
package desktop

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// displayRe 校验 X11 显示号（:0、:1 …）。
var displayRe = regexp.MustCompile(`^:\d+$`)

// CurrentConfig 返回当前生效的连接参数（口令只回传是否已设置）。
func CurrentConfig() desktopdata.ConfigView {
	opt := currentOptions()
	return desktopdata.ConfigView{
		Enabled:         opt.Enabled,
		Display:         opt.Display,
		VNCAddr:         opt.VNCAddr,
		VNCAddrForGuacd: opt.VNCAddrForGuacd,
		GuacdAddr:       opt.GuacdAddr,
		AutoStartVNC:    opt.AutoStartVNC,
		VNCPasswordSet:  strings.Compare(opt.VNCPassword, ``) != 0,
	}
}

// SaveConfig 校验并持久化 [desktop] 参数，随后热应用；采集地址变化时回收旧 x11vnc，
// 让下一次连接按新端口重新拉起。
func SaveConfig(in desktopdata.ConfigUpdate) (desktopdata.ConfigView, error) {
	display := strings.TrimSpace(in.Display)
	if !displayRe.MatchString(display) {
		return desktopdata.ConfigView{}, fmt.Errorf(`显示号格式应为 :0、:1 这类形式（当前 %q）`, display)
	}
	vncAddr, err := validateHostPort(in.VNCAddr, `采集地址`)
	if err != nil {
		return desktopdata.ConfigView{}, err
	}
	if !isLocalAddr(vncAddr) {
		return desktopdata.ConfigView{}, fmt.Errorf(`采集地址 %q 不是本机地址：面板只探测/拉起本机 VNC`, vncAddr)
	}
	if host, _, splitErr := net.SplitHostPort(vncAddr); splitErr == nil && (strings.Compare(host, `0.0.0.0`) == 0 || strings.Compare(host, `::`) == 0) {
		return desktopdata.ConfigView{}, fmt.Errorf(`采集地址不能绑定 %s：需要可探测的具体本机地址`, host)
	}
	guacdAddr, err := validateHostPort(in.GuacdAddr, `guacd 地址`)
	if err != nil {
		return desktopdata.ConfigView{}, err
	}
	forGuacd := strings.TrimSpace(in.VNCAddrForGuacd)
	if strings.Compare(forGuacd, ``) != 0 {
		if forGuacd, err = validateHostPort(forGuacd, `guacd 视角采集地址`); err != nil {
			return desktopdata.ConfigView{}, err
		}
	}

	path := currentConfigFile()
	if strings.Compare(path, ``) == 0 {
		return desktopdata.ConfigView{}, errors.New(`未找到面板配置文件（config.toml），无法保存到磁盘`)
	}
	old := currentOptions()
	values := map[string]string{
		`enabled`:            strconv.FormatBool(in.Enabled),
		`display`:            display,
		`vnc_addr`:           vncAddr,
		`auto_start_vnc`:     strconv.FormatBool(in.AutoStartVNC),
		`guacd_addr`:         guacdAddr,
		`vnc_addr_for_guacd`: forGuacd,
	}
	if in.VNCPassword != nil {
		values[`vnc_password`] = strings.TrimSpace(*in.VNCPassword)
	}
	if err := mergeDesktopConfig(path, values, false); err != nil {
		return desktopdata.ConfigView{}, fmt.Errorf(`写入 [desktop] 配置失败：%w`, err)
	}
	applyDesktopConfig()
	// 采集地址换了：旧端口上的 x11vnc 让位，下一次连接会在新地址重新拉起
	if strings.Compare(old.VNCAddr, vncAddr) != 0 {
		Shutdown()
	}
	// 口令变了：重启 x11vnc 使新口令生效（空串=清除→随机）
	if in.VNCPassword != nil {
		password := strings.TrimSpace(*in.VNCPassword)
		if strings.Compare(password, ``) == 0 {
			Shutdown()
			vncState.mu.Lock()
			vncState.password = ``
			vncState.mu.Unlock()
		} else {
			_ = RestartVNCWithPassword(password)
		}
	}
	return CurrentConfig(), nil
}

// ResetVNCPassword 重置 VNC 口令为随机值并重启 x11vnc。
func ResetVNCPassword() error {
	path := currentConfigFile()
	if strings.Compare(path, ``) != 0 {
		values := map[string]string{`vnc_password`: ``}
		if err := mergeDesktopConfig(path, values, false); err != nil {
			return fmt.Errorf(`清除 [desktop] vnc_password 失败：%w`, err)
		}
		applyDesktopConfig()
	}
	return RestartVNCWithPassword(``)
}

// validateHostPort 校验 host:port 并返回去空白后的值。
func validateHostPort(value, label string) (string, error) {
	value = strings.TrimSpace(value)
	host, port, err := net.SplitHostPort(value)
	if err != nil || strings.Compare(strings.TrimSpace(host), ``) == 0 {
		return ``, fmt.Errorf(`%s格式应为 host:port（当前 %q）`, label, value)
	}
	n, convErr := strconv.Atoi(port)
	if convErr != nil || n <= 0 || n > 65535 {
		return ``, fmt.Errorf(`%s端口需在 1-65535（当前 %q）`, label, port)
	}
	return value, nil
}
