// termsecurity.go 宿主机终端安全码重置命令行。
//
// 用法：
//
//	GoPanel -rsc                 # 清除安全码：终端回落为纯 IP 白名单准入
//	GoPanel -rsc=<新安全码>       # 直接把安全码重置为该值（跳过旧码校验）
//
// 存在意义：安全码只在库里留加盐摘要，忘记旧码时网页端改不动（修改必须验旧码），
// 命令行是这条场景的唯一出口——与 -rp（忘记登录密码）、-sr（忘记安全入口）
// 同一类排障命令，前提都是操作者已持有服务器权限。
//
// 为什么「清除」是默认动作：遗忘时最需要的是**先恢复可控状态**。清掉后终端
// 回到 IP 白名单准入（fail-closed），再从白名单内重新设一枚记得住的安全码。
//
// 退出码：0 成功 / 1 失败（数据库不可达、安全码格式不合法、主密钥缺失）。
// 与 -rp 的「失败也退 0」不同：本命令会被运维脚本与自动化调用，静默成功会让
// 「以为已经重置」的假象一路带到下一次登录尝试。
//
// 环境变量：GOPANEL_RESET_SECURITY_CODE=1 等价 -rsc（清除）；
// 其余取值等价 -rsc=<取值>（直接重置为该安全码）。
package app

import (
	"fmt"
	"os"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// envResetSecurityCode 重置宿主机终端安全码的环境变量
const envResetSecurityCode = "GOPANEL_RESET_SECURITY_CODE" // #nosec G101 -- 环境变量名，非凭据值

// terminalSecurityResetOptions 安全码重置的最终生效参数。
type terminalSecurityResetOptions struct {
	code string // 新安全码（空 = 清除）
}

// terminalSecurityResetRequested 是否请求了安全码重置（命令行或环境变量任一命中）。
func terminalSecurityResetRequested(cli Options) bool {
	return cli.ResetCode || strings.Compare(strings.TrimSpace(os.Getenv(envResetSecurityCode)), "") != 0
}

// terminalSecurityResetOptionsOf 合并命令行与环境变量来源（命令行优先）。
func terminalSecurityResetOptionsOf(cli Options) terminalSecurityResetOptions {
	if strings.Compare(cli.ResetCodeValue, ``) != 0 {
		return terminalSecurityResetOptions{code: cli.ResetCodeValue}
	}
	if value := strings.TrimSpace(os.Getenv(envResetSecurityCode)); strings.Compare(value, ``) != 0 && !EnvBoolValue(value) {
		return terminalSecurityResetOptions{code: value}
	}
	return terminalSecurityResetOptions{}
}

// runTerminalSecurityResetCommand 读取配置后执行重置（不初始化日志与服务）。
func runTerminalSecurityResetCommand(confFile string, opts terminalSecurityResetOptions) int {
	cfg, err := config.Load(confFile)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "无法读取配置（%s）：%v\n", confFile, err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml 的 db 段")
		return 1
	}
	// 与服务读同一份库：sqlite 相对路径按安装目录重锚（同 -rp）
	anchorSQLitePath(cfg)
	// 写入摘要需要与服务同一把主密钥：找不到就报错，绝不新建
	if strings.Compare(opts.code, ``) != 0 {
		if err := anchorKeyFilePath(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "重置安全码失败：%v\n", err)
			_, _ = fmt.Fprintln(os.Stderr, "提示: 服务用环境变量提供主密钥时，本命令也需带上同一个 GOPANEL_BASTION_KEY")
			return 1
		}
		if err := secret.EnsureMasterKey(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "重置安全码失败：主密钥不可用（%v）\n", err)
			_, _ = fmt.Fprintln(os.Stderr, "提示: 请先启动一次 GoPanel 生成主密钥，或与面板服务使用同一个 GOPANEL_BASTION_KEY")
			return 1
		}
	}

	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "重置安全码失败：数据库连接失败（%v）\n", err)
		_, _ = fmt.Fprintf(os.Stderr, "数据库摘要: %s\n", cfg.DB.Summary())
		return 1
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	// 屏蔽 GORM 控制台噪声（record not found 等），保证输出可被脚本解析
	db.Logger = db.Logger.LogMode(gormlogger.Silent)
	store.SetDefault(db)
	return runTerminalSecurityReset(opts)
}

// runTerminalSecurityReset 执行重置并返回退出码。
func runTerminalSecurityReset(opts terminalSecurityResetOptions) int {
	if strings.Compare(opts.code, ``) == 0 {
		if err := sshs.ResetTerminalSecurity(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "清除宿主机终端安全码失败：%v\n", err)
			_, _ = fmt.Fprintln(os.Stderr, "提示: 确认数据库已初始化（面板至少启动过一次）后重试")
			return 1
		}
		_, _ = fmt.Fprintln(os.Stdout, "宿主机终端安全码已清除：终端回到 IP 白名单准入")
		_, _ = fmt.Fprintln(os.Stdout, "提示: 需要再次启用安全码时，从白名单来源登录后台「SSH 管理 → 宿主机终端」重新设置")
		return 0
	}
	view, err := sshs.SetTerminalSecurityCodeForced(opts.code)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "重置宿主机终端安全码失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "要求: 安全码长度 4-64 位")
		return 1
	}
	_, _ = fmt.Fprintln(os.Stdout, "宿主机终端安全码已重置（旧安全码立即失效）")
	_, _ = fmt.Fprintf(os.Stdout, "更新时间: %d\n", view.UpdatedAt)
	_, _ = fmt.Fprintln(os.Stdout, "提示: 已通过校验的登录会话需重新输入安全码；请妥善保管新安全码")
	return 0
}
