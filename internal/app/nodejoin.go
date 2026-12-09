// nodejoin.go 节点接入命令行（向某台主节点发起接入申请）。
//
// 用法（在**子节点**上执行，URL 取主节点面板当前访问地址）：
//
//	gopanel -node-join=http://10.0.0.1:12395
//
// 接入是「申请-审批」模型：本命令保存主节点地址并提交申请，随后需要主节点
// 管理员在「主机节点 - 待审批」里同意；同意后子节点刷新「本机接入」即可领取
// 与该节点 UUID 绑定的专属 API Key（无需再手工粘贴任何东西）。
//
// 两个必须卡死的前置条件（否则表现为「命令成功但一直 401」）：
//  1. 主密钥必须与服务同源 —— 默认密钥文件 data/master.key 是相对路径，
//     而本命令常在任意目录执行；若就地解析不到就会**新建一把新密钥**，
//     用它加密的申请凭据服务端解不开。这里按安装目录重锚，找不到就明确报错、绝不新建。
//  2. SQLite 相对路径同理，按安装目录重锚（复用 -rp 的 anchorSQLitePath）。
//
// 退出码：0 申请已提交 / 1 失败 / 2 用法错误（缺参数、地址非法）。
// 与 -rp 这类「无论如何退 0」的排障命令不同：本命令会被脚本调用，必须能感知失败。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gormlogger "gorm.io/gorm/logger"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	nodeagentsvc "cnb.cool/liumou178/GoPanel/internal/service/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// nodeJoinOptions 节点接入申请的最终生效参数。
type nodeJoinOptions struct {
	master  string // 主节点访问地址
	address string // 本机面板地址（可选，缺省自动推断）
}

// nodeJoinRequested 是否请求了节点接入（两个参数任一出现即视为请求，
// 缺项报用法错误——只给一半参数是最常见的误用）。
func nodeJoinRequested(cli Options) bool {
	return strings.Compare(cli.NodeJoin, ``) != 0 || strings.Compare(cli.NodeJoinAddress, ``) != 0
}

// nodeJoinOptionsOf 提取节点接入参数。
func nodeJoinOptionsOf(cli Options) nodeJoinOptions {
	return nodeJoinOptions{master: cli.NodeJoin, address: cli.NodeJoinAddress}
}

// runNodeJoinCommand 读取配置后提交申请（命令行入口，不初始化日志与服务）。
func runNodeJoinCommand(confFile string, opts nodeJoinOptions) int {
	if strings.Compare(opts.master, ``) == 0 {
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
		_, _ = fmt.Fprintf(os.Stderr, "接入申请失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 服务用环境变量提供主密钥时，本命令也需带上同一个 GOPANEL_BASTION_KEY")
		return 1
	}
	return runNodeJoin(cfg, opts)
}

// runNodeJoin 写库并提交申请，返回退出码。
func runNodeJoin(cfg *config.Config, opts nodeJoinOptions) int {
	// 主密钥不可用（未初始化 / 文件不可读）时直接失败：
	// 此刻若继续，加密会失败或退化成另一把密钥，申请凭据必然解不开
	if err := secret.EnsureMasterKey(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "接入申请失败：主密钥不可用（%v）\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 请先启动一次 GoPanel 生成主密钥，或与面板服务使用同一个 GOPANEL_BASTION_KEY")
		return 1
	}

	db, err := store.Open(cfg.DB)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "接入申请失败：数据库连接失败（%v）\n", err)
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
	master, err := svc.SetJoin(opts.master)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "接入申请失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 主节点地址需形如 http://10.0.0.1:12395；数据库表尚未建立时请先完成安装向导")
		return 1
	}

	// 第二步：向主节点提交申请——节点记录只能由一张被批准后的申请产生
	result, err := svc.RequestJoin(master, opts.address)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "主节点地址已保存，但提交申请失败：%v\n", err)
		_, _ = fmt.Fprintln(os.Stderr, "提示: 检查到主节点的网络连通性后，重新执行同一条命令即可（幂等）")
		return 1
	}

	_, _ = fmt.Fprintln(os.Stdout, "接入申请已提交，等待主节点管理员同意：")
	_, _ = fmt.Fprintf(os.Stdout, "  主节点地址: %s\n", strings.TrimRight(master, `/`))
	_, _ = fmt.Fprintf(os.Stdout, "  申请 ID   : %s\n", result.ApplyUuid)
	_, _ = fmt.Fprintln(os.Stdout, "提示: 主节点同意后，回到本机「主机节点 → 本机接入」点刷新即可领取专属 API Key")
	return 0
}

// anchorKeyFilePath 把主密钥文件路径重锚到安装目录，找不到即报错（绝不新建密钥）。
//
// 为什么必须：secret 在「环境变量缺失 + 密钥文件不存在」时会自动生成一把新密钥。
// 接入命令在任意工作目录执行时相对路径必然找不到，于是悄悄生成新密钥并加密
// 申请凭据 —— 服务端用自己的主密钥解密失败，表现为「申请提交成功、审批后一直
// 领不到 Key」，且毫无报错线索。
func anchorKeyFilePath() error {
	if strings.Compare(strings.TrimSpace(os.Getenv(secret.EnvKey)), ``) != 0 {
		return nil // 密钥来自环境变量，与服务同源即可
	}
	path := secret.KeyFilePath()
	if strings.Compare(path, ``) == 0 || filepath.IsAbs(path) {
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		return nil // 当前目录下就有（已 cd 到安装目录）
	}
	dir := executableDirProbe()
	if strings.Compare(dir, ``) == 0 {
		return nil
	}
	anchored := filepath.Join(dir, path)
	if _, err := os.Stat(anchored); err != nil {
		return fmt.Errorf(`未找到主密钥文件 %s`, anchored)
	}
	secret.SetKeyFile(anchored)
	return nil
}

// nodeJoinUsage 节点接入命令的用法提示。
const nodeJoinUsage = `节点接入命令用法（在子节点上执行）:

  gopanel -node-join=<主节点访问地址> [-node-address=<本机面板地址>]

示例:
  gopanel -node-join=http://10.0.0.1:12395

说明:
  - 值只能用 ` + "`=`" + ` 传入（地址含冒号与斜杠，不支持空格分隔写法）
  - 地址取主节点面板当前访问地址；提交后需主节点管理员在「主机节点 → 待审批」同意
  - 同意后回到本机「主机节点 → 本机接入」刷新，即可领取与该节点绑定的专属 API Key
  - node-address 可选：主节点访问本机面板的地址；缺省按站点地址或到主节点的出口 IP + 面板端口自动推断
`
