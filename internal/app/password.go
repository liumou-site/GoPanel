// password.go 重置后台登录密码命令行。
//
// 用法：
//
//	GoPanel -rp                    # 管理员（创始人）密码重置为随机值并打印；
//	                               # 无任何用户时随机创建一个管理员账号
//	GoPanel -rp=<新密码>            # 管理员（创始人）密码重置为指定值
//	GoPanel -rp=<用户名>:<新密码>    # 重置指定用户的密码；该用户不存在时创建它
//
// 存在意义：管理员忘记密码且没有其他可用账号时，面板无法自行找回——
// 与安全入口的 -sr 一样，命令行是这条场景的唯一出口（操作者已持有服务器权限）。
// 面板已初始化但用户被直接从数据库删除时，安装向导不会再次出现，本命令
// 直接补一个管理员账号（随机用户名/密码），保证排障出口始终可用。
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

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 重置密码相关的环境变量
const envResetPassword = "GOPANEL_RESET_PASSWORD" // #nosec G101 -- 环境变量名，非凭据值

// pwAlphabet 随机密码字符集（去掉 0/O/1/l/I 等易混淆字符），
// 同时含大小写字母与数字，天然满足「至少两类」的强度规则
const pwAlphabet = `abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789`

// randomPasswordLen 随机密码长度
const randomPasswordLen = 16

// usernameAlphabet 随机用户名字符集（去易混淆字符；字母数字组合，
// 满足安装向导的用户名规则 ^[A-Za-z0-9_.@-]+$）
const usernameAlphabet = `abcdefghjkmnpqrstuvwxyz23456789`

// randomUsername 生成随机管理员用户名：admin- 前缀 + 8 位随机，
// 总长 14，稳定落在安装向导的用户名长度与字符集规则内。
func randomUsername() (string, error) {
	suffix, err := randomString(usernameAlphabet, 8)
	if err != nil {
		return ``, err
	}
	return `admin-` + suffix, nil
}

// randomString 从字符集中取 n 个随机字符（crypto/rand，掩码拒绝采样避免取模偏差）。
func randomString(alphabet string, n int) (string, error) {
	if n <= 0 || strings.Compare(alphabet, ``) == 0 {
		return ``, fmt.Errorf("randomString: 非法参数 n=%d", n)
	}
	mask := 1
	for mask < len(alphabet) {
		mask <<= 1
	}
	mask--
	out := make([]byte, 0, n)
	for len(out) < n {
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			return ``, err
		}
		for _, b := range buf {
			if int(b)&mask < len(alphabet) {
				out = append(out, alphabet[int(b)&mask])
				if len(out) == n {
					break
				}
			}
		}
	}
	return string(out), nil
}

// passwordOptions 后台密码重置的最终生效选项。
type passwordOptions struct {
	spec string // <用户名>:<新密码> 或 <新密码>（空=随机生成）
}

// passwordRequested 是否请求了密码重置（命令行或环境变量任一命中）。
func passwordRequested(cli Options) bool {
	return cli.ResetPW || strings.Compare(strings.TrimSpace(os.Getenv(envResetPassword)), "") != 0
}

// passwordOptionsOf 合并命令行与环境变量来源（命令行优先）。
func passwordOptionsOf(cli Options) passwordOptions {
	if strings.Compare(cli.ResetPWValue, "") != 0 {
		return passwordOptions{spec: cli.ResetPWValue}
	}
	if value := strings.TrimSpace(os.Getenv(envResetPassword)); strings.Compare(value, "") != 0 && !EnvBoolValue(value) {
		return passwordOptions{spec: value}
	}
	return passwordOptions{}
}

// splitPasswordSpec 拆分 -rp 的取值：<用户名>:<新密码> 或纯 <新密码>。
// 按第一个冒号拆分（密码本身可含冒号）；冒号前为空时整体视为密码。
func splitPasswordSpec(spec string) (username, password string) {
	before, after, found := strings.Cut(spec, ":")
	if !found || strings.Compare(strings.TrimSpace(before), "") == 0 {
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
// 与 -se/-sr 一致：排障命令失败仍以 0 退出，避免调用方误判进程崩溃。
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
// 刻意不执行 store.Migrate：未安装的库不该被命令行顺手建表——目标用户
// 不存在时会尝试直接创建（初始化后用户被删的自愈路径），连表都没有的
// 空库会在创建失败时给出安装向导提示。
func runPassword(cfg *config.Config, opts passwordOptions) int {
	username, password := splitPasswordSpec(opts.spec)
	specifiedUser := strings.Compare(username, ``) != 0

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
	svc := setupsvc.New(repo)
	target, err := resolveResetTarget(repo, username)
	created := false
	if err != nil {
		// 目标用户不存在：不直接报错，改为创建（-rp 的存在意义是恢复入口）。
		// 主要适配「面板已完成初始化、但用户被直接从数据库删除」——此时安装
		// 向导不会再次出现，命令行是唯一出口；未指定用户名时随机生成一个。
		created = true
		if strings.Compare(username, ``) == 0 {
			if username, err = randomUsername(); err != nil {
				_, _ = fmt.Fprintf(os.Stdout, "生成随机用户名失败：%v\n", err)
				return 0
			}
		}
		if verr := svc.ValidateUsername(username); verr != nil {
			_, _ = fmt.Fprintf(os.Stdout, "用户名不满足要求：%v\n", verr)
			return 0
		}
	}

	// 未指定新密码时生成随机密码
	if strings.Compare(password, "") == 0 {
		password, err = generateRandomPassword()
		if err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "生成随机密码失败：%v\n", err)
			return 0
		}
	}
	// 与安装向导同一套强度规则，避免重置出一个连面板自己都不接受的密码
	if err = svc.ValidatePassword(password); err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "新密码不满足要求：%v\n", err)
		_, _ = fmt.Fprintln(os.Stdout, "要求: 8-64 位，至少包含字母、数字、符号中的两类")
		return 0
	}

	if created {
		// 命令行恢复路径（宿主机 shell 内执行）：直接建号并绑定内置 admin 角色，
		// 不走安装接口（安装接口只允许在空库上创建管理员，见 SEC-01）。
		if err = repo.CreateAdmin(username, password); err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "创建管理员账号失败：%v\n", err)
			_, _ = fmt.Fprintln(os.Stdout, "提示: 若面板从未初始化（库中无任何表），请先在浏览器完成安装向导")
			return 0
		}
		if specifiedUser {
			_, _ = fmt.Fprintf(os.Stdout, "用户 %q 不存在，已创建该管理员账号，请使用以下账号登录：\n", username)
		} else {
			_, _ = fmt.Fprintln(os.Stdout, "未找到任何用户，已随机创建管理员账号，请使用以下账号登录：")
		}
		_, _ = fmt.Fprintf(os.Stdout, "用户名: %s\n", username)
		_, _ = fmt.Fprintf(os.Stdout, "新密码: %s\n", password)
		_, _ = fmt.Fprintln(os.Stdout, "提示: 请妥善保管新密码；登录地址与安全入口保持不变")
		return 0
	}

	if target == nil {
		_, _ = fmt.Fprintln(os.Stdout, "重置密码失败：未找到目标用户")
		return 0
	}

	if err = repo.UpdatePassword(target, password); err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "重置密码失败：%v\n", err)
		return 0
	}

	_, _ = fmt.Fprintln(os.Stdout, "后台密码已重置，请使用以下账号重新登录：")
	_, _ = fmt.Fprintf(os.Stdout, "用户名: %s\n", target.Username)
	_, _ = fmt.Fprintf(os.Stdout, "新密码: %s\n", password)
	if strings.EqualFold(target.Disabled, `Y`) {
		_, _ = fmt.Fprintf(os.Stdout, "注意: 该账号当前处于禁用状态，请先在数据库中恢复或由其他管理员启用\n")
	}
	_, _ = fmt.Fprintln(os.Stdout, "提示: 请妥善保管新密码；登录地址与安全入口保持不变")
	return 0
}

// resolveResetTarget 确定重置目标：指定用户名时精确查找，否则取创始人（最早创建的用户）。
func resolveResetTarget(repo *user.Repo, username string) (*ngingdata.User, error) {
	if strings.Compare(username, "") != 0 {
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
