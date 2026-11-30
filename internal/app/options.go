// options.go 面板启动选项：入口 main.go 传参解析的结果载体。
//
// 位置约定：传参解析在根 main.go（入口职责），本包只定义「解析结果的形状」
// 并消费它——runCommandModes 与各 *OptionsOf 以本结构字段为接口，
// 不感知解析实现（pflag / 单横线写法归一都在根包）。
package app

// Options 命令行解析结果（由根 main.go 的 parseArgs 填充）。
type Options struct {
	Config       string // 配置文件路径（-c / -config）
	Version      bool   // 输出版本
	Help         bool   // 显示帮助（帮助输出在根 main.go 处理）
	Entry        bool   // 打印安全访问入口 URL（-se）
	Reset        bool   // 重置安全入口随机路径（-sr）
	DisableEntry bool   // 关闭安全入口（-sd）：启用状态下被锁在外面时的命令行出口
	BaseURL      string // 站点地址前缀（-se=URL / -sr=URL）
	ResetPW      bool   // 重置后台密码（-rp）
	ResetPWValue string // -rp=<新密码> 或 -rp=<用户名>:<新密码>（空=随机生成）
	// ResetCode 重置宿主机终端安全码（-rsc）：不带值时清除（回落 IP 白名单），
	// 带值时把安全码直接改为该值（跳过旧码校验，操作者已持有服务器权限）。
	ResetCode      bool
	ResetCodeValue string
	Install        bool   // 注册 systemd 服务并启动（-install，基于 glsm）
	Uninstall      bool   // 卸载 systemd 服务（-uninstall）
	ServiceAct     string // 服务操作 status/start/stop/restart（-service <action>）
	// ServiceInvalid -service 缺少操作名：必须报错退出，
	// 静默忽略会让本命令退化成「启动服务」（默认行为），与调用方预期完全相反
	ServiceInvalid bool
	Upgrade        string // 更新检查 / 升级（-upgrade[=check|cancel]，见 upgrade.go）
	UpgradeSet     bool   // 是否显式出现 -upgrade（区分「未用」与「裸 -upgrade」）
	NodeJoin       string // 节点接入：主节点访问地址（-node-join=<URL>，见 nodejoin.go）
	// NodeJoinAddress 节点接入：本机面板地址（-node-address=<URL>，可选）。
	// 缺省时按「站点地址 → 到主节点的出口 IP + 面板端口」自动推断，
	// 多网卡 / NAT 场景下用它显式指定主节点该用哪个地址访问本机。
	NodeJoinAddress string
	// NodeJoinInvalid 出现裸 -node-join / -node-address（缺值）：必须报错退出。
	// 这类选项的值是地址，含冒号与斜杠，无法用空格分隔写法传递；
	// 静默忽略会让接入命令看起来执行成功，实际什么都没写入。
	NodeJoinInvalid bool
	// Port 面板监听端口（-p / --port）：仅显式传参时非零。
	// 默认值链在根包 flag 定义处完成（envPortDefault：环境变量 → 12395），
	// 显式传参覆盖环境变量 = 临时修改调试；未传参时环境变量经
	// config 的 viper 接线（bindings.go）照常优先于配置文件
	Port int
	// PortSet 显式出现 -p / --port（区别于「未传参」）
	PortSet bool
	// PortInvalid 端口非法（非数字 / 超出 1-65535）：入口 main() 必须报错退出，
	// 静默继续会让「改端口」看起来成功实则没生效
	PortInvalid bool
}
