// password.go 重置后台登录密码命令行。
//
// 用法：
//
//	GoPanel -rp                    # 管理员（创始人）密码重置为随机值并打印
//	GoPanel -rp=<新密码>            # 管理员（创始人）密码重置为指定值
//	GoPanel -rp=<用户名>:<新密码>    # 重置指定用户的密码
//
// 存在意义：管理员忘记密码且没有其他可用账号时，面板无法自行找回——
// 与安全入口的 -sr 一样，命令行是这条场景的唯一出口（操作者已持有服务器权限）。
//
// 环境变量优先：GOPANEL_RESET_PASSWORD=1 等价 -rp（随机密码），
// 其余取值等价 -rp=<取值>（纯密码或 用户名:密码）。
// 密码强度与安装向导同一套规则（8-64 位，至少含字母/数字/符号两类）。
package app

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nging"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	setupsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/setup"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// 重置密码相关的环境变量
const envResetPassword = "GOPANEL_RESET_PASSWORD" // #nosec G101 -- 环境变量名，非凭据值

// pwAlphabet 随机密码字符集（去掉 0/O/1/l/I 等易混淆字符），
// 同时含大小写字母与数字，天然满足「至少两类」的强度规则
const pwAlphabet = `abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789`

// randomPasswordLen 随机密码长度
const randomPasswordLen = 16

// passwordOptions 后台密码重置的最终生效选项。
type passwordOptions struct {
	spec string // <用户名>:<新密码> 或 <新密码>（空=随机生成）
}

// passwordRequested 是否请求了密码重置（命令行或环境变量任一命中）。
func passwordRequested(cli cliOptions) bool {
	return cli.resetPW || strings.TrimSpace(os.Getenv(envResetPassword)) != ""
}

// passwordOptionsOf 合并命令行与环境变量来源（命令行优先）。
func passwordOptionsOf(cli cliOptions) passwordOptions {
	if cli.resetPWValue != "" {
		return passwordOptions{spec: cli.resetPWValue}
	}
	if value := strings.TrimSpace(os.Getenv(envResetPassword)); value != "" && !envBoolValue(value) {
		return passwordOptions{spec: value}
	}
	return passwordOptions{}
}

// splitPasswordSpec 拆分 -rp 的取值：<用户名>:<新密码> 或纯 <新密码>。
// 按第一个冒号拆分（密码本身可含冒号）；冒号前为空时整体视为密码。
func splitPasswordSpec(spec string) (username, password string) {
	before, after, found := strings.Cut(spec, ":")
	if !found || strings.TrimSpace(before) == "" {
		return "", strings.TrimSpace(spec)
	}
	return strings.TrimSpace(before), strings.TrimSpace(after)
}

// generateRandomPassword 生成随机密码（crypto/rand，拒绝采样避免取模偏差）。
// 强制含小写、大写、数字各一，保证满足「至少两类」的强度规则
func generateRandomPassword() (string, error) {
	randChar := func(alphabet string) (byte, error) {
		// 取字符集长度向上取整的 2 的幂做掩码，越界值丢弃重抽
		mask := 1
		for mask < len(alphabet) {
			mask <<= 1
		}
		mask--
		buf := make([]byte, 1)
		for {
			if _, err := rand.Read(buf); err != nil {
				return 0, err
			}
			if int(buf[0])&mask < len(alphabet) {
				return alphabet[int(buf[0])&mask], nil
			}
		}
	}
	lower := `abcdefghjkmnpqrstuvwxyz`
	upper := `ABCDEFGHJKLMNPQRSTUVWXYZ`
	out := make([]byte, 0, randomPasswordLen)
	// 前三位固定小写 / 大写 / 数字各一，其余从全字符集随机补齐
	for _, alphabet := range []string{lower, upper, `23456789`} {
		c, err := randChar(alphabet)
		if err != nil {
			return "", err
		}
		out = append(out, c)
	}
	for len(out) < randomPasswordLen {
		c, err := randChar(pwAlphabet)
		if err != nil {
			return "", err
		}
		out = append(out, c)
	}
	// Fisher-Yates 洗牌，打散固定类别位
	for i := len(out) - 1; i > 0; i-- {
		buf := make([]byte, 1)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		j := int(buf[0]) % (i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

// runPasswordCommand 读取配置后执行密码重置（命令行入口，不初始化日志与服务）。
// 与 -se/-sr 一致：排障命令失败仍以 0 退出，避免容器调用方误判进程崩溃。
func runPasswordCommand(confFile string, opts passwordOptions) int {
	cfg, err := config.Load(confFile)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法读取配置（%s）：%v\n", confFile, err)
		_, _ = fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml 的 db 段（db.type 可选 sqlite / mysql / mariadb / postgres，默认 sqlite）")
		return 0
	}
	// 相对 sqlite 路径按安装目录重锚：任意 cwd 执行都能读到服务的同一个库
	anchorSQLitePath(cfg)
	return runPassword(cfg, opts)
}

// runPassword 执行密码重置并返回退出码。
//
// 数据库不可用（连接失败 / 尚未安装）时不返回非零码，仅打印提示。
// 刻意不执行 store.Migrate：未安装的库不该被命令行顺手建表。
func runPassword(cfg *config.Config, opts passwordOptions) int {
	username, password := splitPasswordSpec(opts.spec)

	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法重置密码：数据库连接失败（%v）\n", err)
		_, _ = fmt.Fprintf(os.Stdout, "数据库摘要: %s\n", cfg.DB.Summary())
		_, _ = fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_DB_* / DB_* 环境变量或 /etc/gopanel/config.toml 的 db 段后重试")
		return 0
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	// 屏蔽 GORM 默认控制台日志（record not found 等噪声干扰 docker exec 肉眼读取）
	db.Logger = db.Logger.LogMode(gormlogger.Silent)
	store.SetDefault(db)

	repo := user.New()
	target, err := resolveResetTarget(repo, username)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法重置密码：%v\n", err)
		_, _ = fmt.Fprintln(os.Stdout, "提示: 面板尚未安装（无任何用户）时请先完成安装向导")
		return 0
	}

	// 未指定新密码时生成随机密码
	if password == "" {
		password, err = generateRandomPassword()
		if err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "生成随机密码失败：%v\n", err)
			return 0
		}
	}
	// 与安装向导同一套强度规则，避免重置出一个连面板自己都不接受的密码
	if err = setupsvc.New(repo).ValidatePassword(password); err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "新密码不满足要求：%v\n", err)
		_, _ = fmt.Fprintln(os.Stdout, "要求: 8-64 位，至少包含字母、数字、符号中的两类")
		return 0
	}
	if err = repo.UpdatePassword(target, password); err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "重置密码失败：%v\n", err)
		return 0
	}

	_, _ = fmt.Fprintln(os.Stdout, "后台密码已重置，请使用以下账号重新登录：")
	_, _ = fmt.Fprintf(os.Stdout, "用户名: %s\n", target.Username)
	_, _ = fmt.Fprintf(os.Stdout, "新密码: %s\n", password)
	if target.Disabled == `Y` {
		_, _ = fmt.Fprintf(os.Stdout, "注意: 该账号当前处于禁用状态，请先在数据库中恢复或由其他管理员启用\n")
	}
	_, _ = fmt.Fprintln(os.Stdout, "提示: 请妥善保管新密码；登录地址与安全入口保持不变")
	return 0
}

// resolveResetTarget 确定重置目标：指定用户名时精确查找，否则取创始人（最早创建的用户）。
func resolveResetTarget(repo *user.Repo, username string) (*ngingdata.User, error) {
	if username != "" {
		u, err := repo.GetByUsername(username)
		if err != nil {
			return nil, fmt.Errorf("用户 %q 不存在", username)
		}
		return u, nil
	}
	u, err := repo.FirstUser()
	if err != nil {
		return nil, fmt.Errorf("未找到任何用户")
	}
	return u, nil
}
