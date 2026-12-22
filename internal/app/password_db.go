// password_db.go `-rp` 重置管理员密码时的数据库密码输入与重置目标解析。
//
// 非 SQLite 数据库不再使用配置文件里的密码自动连接：先打印配置中的连接地址
// 与用户名，再由操作者在终端输入数据库密码（不回显）覆盖配置中的密码。
package app

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// openPasswordDB 准备数据库密码并打开连接（失败时打印提示并返回 nil）。
func openPasswordDB(cfg *config.Config) *gorm.DB {
	if err := prepareDBPassword(cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法重置密码：%v\n", err)
		return nil
	}
	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "无法重置密码：数据库连接失败（%v）\n", err)
		_, _ = fmt.Fprintf(os.Stdout, "数据库摘要: %s\n", cfg.DB.Summary())
		_, _ = fmt.Fprintln(os.Stdout, "提示: 检查 GOPANEL_DB_* / DB_* 环境变量或 /etc/gopanel/config.toml 的 db 段后重试")
		return nil
	}
	return db
}

// prepareDBPassword 在连接数据库前准备密码：
//   - SQLite 本地文件无需密码，直接返回 nil；
//   - 非 SQLite：打印配置中的连接地址与用户名，从终端读取数据库密码并覆盖
//     cfg.DB.Password（不沿用配置文件中的密码）。
func prepareDBPassword(cfg *config.Config) error {
	driver, err := config.NormalizeDBType(cfg.DB.Type)
	if err != nil || driver == config.DriverSQLite {
		// 类型非法留给 store.Open 报错，保持原有错误提示
		return nil
	}
	_, _ = fmt.Fprintf(os.Stdout, "数据库连接信息（来自配置）：类型=%s 地址=%s 数据库=%s 用户名=%s\n",
		driver, cfg.DB.EndpointWithDefault(), cfg.DB.Database, cfg.DB.User)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("非 SQLite 数据库需要从终端输入数据库密码（docker exec 请加 -it）")
	}
	_, _ = fmt.Fprint(os.Stdout, "请输入数据库密码（输入不回显）: ")
	raw, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(os.Stdout)
	if err != nil {
		return fmt.Errorf("读取数据库密码失败: %w", err)
	}
	cfg.DB.Password = string(raw)
	return nil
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
