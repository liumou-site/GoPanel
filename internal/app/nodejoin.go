// nodejoin.go 节点注册命令行（把本机注册到某台主节点）。
//
// 用法（在**子节点**上执行，URL 取主节点面板当前访问地址）：
//
//	gopanel -node-join=http://10.0.0.1:12395 -node-token=<主节点下发的接入令牌>
//
// 注册只能由节点自己完成：主节点不「添加节点」，只签发注册命令；
// 本命令写入本机接入信息（与面板「主机节点 → 本机接入」表单同一份数据），
// 并立即带令牌向主节点 POST /api/agent/register 自报身份，主节点据此
// 创建节点记录（见 service/nodeagent.RegisterToMaster / service/hostnode.Register）。
//
// 两个必须卡死的前置条件（否则表现为「命令成功但一直 401」）：
//  1. 主密钥必须与服务同源 —— 默认密钥文件 data/master.key 是相对路径，
//     而本命令常在任意目录执行；若就地解析不到就会**新建一把新密钥**，
//     用它加密的令牌服务端解不开。这里按安装目录重锚，找不到就明确报错、绝不新建。
//  2. SQLite 相对路径同理，按安装目录重锚（复用 -rp 的 anchorSQLitePath）。
//
// 退出码：0 成功 / 1 失败 / 2 用法错误（缺参数、地址非法）。
// 与 -rp 这类「无论如何退 0」的排障命令不同：本命令会被脚本调用，必须能感知失败。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
	nodeagentsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodeagent"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// nodeJoinOptions 节点注册的最终生效参数。
type nodeJoinOptions struct {
	master  string // 主节点访问地址
	token   string // 节点接入令牌
	address string // 本机面板地址（可选，缺省自动推断）
}

// nodeJoinRequested 是否请求了节点注册（三个参数任一出现即视为请求，
// 缺项报用法错误——只给一半参数是最常见的误用）。
func nodeJoinRequested(cli cliOptions) bool {
	return cli.nodeJoin != `` || cli.nodeJoinToken != `` || cli.nodeJoinAddress != ``
}

// nodeJoinOptionsOf 提取节点注册参数。
func nodeJoinOptionsOf(cli cliOptions) nodeJoinOptions {
	return nodeJoinOptions{master: cli.nodeJoin, token: cli.nodeJoinToken, address: cli.nodeJoinAddress}
}

// runNodeJoinCommand 读取配置后执行注册（命令行入口，不初始化日志与服务）。
func runNodeJoinCommand(confFile string, opts nodeJoinOptions) int {
	if opts.master == `` || opts.token == `` {
		_, _ = fmt.Fprintln(os.Stderr, strings.TrimSpace(nodeJoinUsage))
		return 2
	}
	cfg, err := config.Load(confFile)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "无法读取配置（%s）：%v\n", confFile, err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 检查 GOPANEL_CONFIG 或 /etc/gopanel/config.toml")
		return 1
	}
	// 与服务读同一份库：sqlite 相对路径按安装目录重锚（同 -rp）
	anchorSQLitePath(cfg)
	// 与服务同一把主密钥：找不到就报错，绝不新建
	if err = anchorKeyFilePath(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "节点注册失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 服务用环境变量提供主密钥时，本命令也需带上同一个 GOPANEL_BASTION_KEY")
		return 1
	}
	return runNodeJoin(cfg, opts)
}

// runNodeJoin 写库并输出结果，返回退出码。
func runNodeJoin(cfg *config.Config, opts nodeJoinOptions) int {
	// 主密钥不可用（未初始化 / 文件不可读）时直接失败：
	// 此刻若继续，加密会失败或退化成另一把密钥，令牌必然解不开
	if err := secret.EnsureMasterKey(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "节点注册失败：主密钥不可用（%v）\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 请先启动一次 GoPanel 生成主密钥，或与面板服务使用同一个 GOPANEL_BASTION_KEY")
		return 1
	}

	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "节点注册失败：数据库连接失败（%v）\n", err)
		_, _ = fmt.Fprintf(os.Stderr, "数据库摘要: %s\n", cfg.DB.Summary())
		return 1
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	// 屏蔽 GORM 控制台噪声（record not found 等），保证输出可直接被脚本解析
	db.Logger = db.Logger.LogMode(gormlogger.Silent)
	store.SetDefault(db)

	svc := nodeagentsvc.New()
	if err := svc.SetJoin(opts.master, opts.token); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "节点注册失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 主节点地址需形如 http://10.0.0.1:12395，令牌为主节点签发的那一串；数据库表尚未建立时请先完成安装向导")
		return 1
	}

	// 第二步：带令牌向主节点自报身份——节点记录只能由这一步创建
	result, err := svc.RegisterToMaster(opts.master, opts.token, opts.address)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "接入信息已保存，但向主节点注册失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 检查到主节点的网络连通性后，重新执行同一条命令即可完成注册（幂等）")
		return 1
	}

	_, _ = fmt.Fprintln(os.Stdout, "节点已注册到主节点：")
	_, _ = fmt.Fprintf(os.Stdout, "  主节点地址: %s\n", strings.TrimRight(opts.master, `/`))
	_, _ = fmt.Fprintf(os.Stdout, "  节点名称  : %s\n", result.Name)
	_, _ = fmt.Fprintf(os.Stdout, "  接入令牌  : 已保存（密文落库，不回显）\n")
	_, _ = fmt.Fprintln(os.Stdout, "提示: 可回到主节点「主机节点」页查看该节点，状态变为在线即接入成功")
	return 0
}

// anchorKeyFilePath 把主密钥文件路径重锚到安装目录，找不到即报错（绝不新建密钥）。
//
// 为什么必须：secret 在「环境变量缺失 + 密钥文件不存在」时会自动生成一把新密钥。
// 注册命令在任意工作目录执行时相对路径必然找不到，于是悄悄生成新密钥并加密令牌 ——
// 服务端用自己的主密钥解密失败，表现为「注册成功、探测一直离线」，且毫无报错线索。
func anchorKeyFilePath() error {
	if strings.TrimSpace(os.Getenv(secret.EnvKey)) != `` {
		return nil // 密钥来自环境变量，与服务同源即可
	}
	path := secret.KeyFilePath()
	if path == `` || filepath.IsAbs(path) {
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		return nil // 当前目录下就有（已 cd 到安装目录）
	}
	dir := executableDirProbe()
	if dir == `` {
		return nil
	}
	anchored := filepath.Join(dir, path)
	if _, err := os.Stat(anchored); err != nil {
		return fmt.Errorf(`未找到主密钥文件 %s`, anchored)
	}
	secret.SetKeyFile(anchored)
	return nil
}

// nodeJoinUsage 节点注册的用法提示。
const nodeJoinUsage = `节点注册命令用法（在子节点上执行）:

  gopanel -node-join=<主节点访问地址> -node-token=<接入令牌> [-node-address=<本机面板地址>]

示例:
  gopanel -node-join=http://10.0.0.1:12395 -node-token=2f1c...（64 位十六进制）

说明:
  - node-join 与 node-token 必须同时提供，值只能用 ` + "`=`" + ` 传入（地址含冒号与斜杠，不支持空格分隔写法）
  - 地址取主节点面板当前访问地址，可在主节点「主机节点」页点「生成注册命令」直接复制整条命令
  - node-address 可选：主节点访问本机面板的地址；缺省按站点地址或到主节点的出口 IP + 面板端口自动推断
  - 令牌是凭据：泄露即等同于该节点被接管，请勿写入脚本或工单
`
