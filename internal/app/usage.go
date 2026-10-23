// usage.go 命令行帮助文本。
//
// master 的「拆分超长文件」重构（PR #116）把 usageText 从 main.go 删掉却未重建，
// 历史背景：某次提交因 .gitignore 的裸 gopanel 规则忽略了本文件，
// 导致根入口编译失败（已修复，规则已收敛）。
package app

const usageText = `GoPanel 后端启动参数（环境变量优先）

用法:
  GoPanel [选项]

选项:
  -c, -config <路径>  配置文件路径，等价环境变量 GOPANEL_CONFIG（默认 /etc/gopanel/config.toml）
  -version           输出版本，等价环境变量 GOPANEL_VERSION=1
  -se, -entry[=URL]  打印当前安全访问入口 URL（安全入口未启用时打印普通登录地址）
                     URL 可选，指定站点地址前缀，如 -se=https://panel.example.com；
                     不指定时列出本机所有网卡 IPv4 拼出的完整登录地址（含回环）
  -sr, -reset-entry[=URL]
                     重置安全入口随机路径并打印新入口 URL（旧地址立即失效），
                     URL 与地址列出口径同 -se
  -sd, -disable-entry
                     关闭安全入口：登录页恢复常规地址（直接访问端口根路径
                     即可进入）。忘记入口且终端可达时的兜底出口；
                     后台「安全入口」页面可随时重新开启
  -upgrade[=check|cancel]
                     检查更新并下载升级包（缺省动作），重启面板后自动替换生效。
                     不带值   检查 + 下载（升级包就绪后提示重启）
                     =check   只检查、不下载（等价 -upgrade=off）
                     =cancel  删除待生效的升级包，放弃本次升级
                     =force   强制重装当前通道最新发布：跳过版本比较与忽略
                              清单（已是最新也重新下载安装，用于升级失败
                              回滚后重装 / 二进制损坏后恢复）
                     输出为「键=值」明细，退出码: 0 已最新 / 10 已就绪 /
                     20 有新版本未下载 / 1 检查或下载失败
  -rp, -reset-password[=<值>]
                    重置后台登录密码：不带值时把管理员（创始人）密码重置为
                    随机密码并打印；<值> 为新密码（重置创始人）或
                    <用户名>:<新密码>（重置指定用户）。密码 8-64 位，
                    至少包含字母/数字/符号中的两类
  -rsc, -reset-security-code[=<值>]
                    重置宿主机终端安全码（忘记旧码时的唯一出口）：不带值时
                    清除安全码，终端回落为 IP 白名单准入；<值> 为新的安全码
                    （4-64 位），直接覆盖并跳过旧码校验。
                    退出码: 0 成功 / 1 失败
  -node-join=<地址> -node-token=<令牌>
                     把本机注册为某主节点的子节点（在**子节点**上执行）。
                     地址取主节点面板当前访问地址，令牌由主节点在
                     节点管理页签发（只显示一次）；两个参数必须同时给出。
                     可在主节点「主机节点」页点「注册命令」直接复制整条命令。
                     退出码: 0 成功 / 1 失败 / 2 用法错误
` + serviceUsageText + `  -h, --help         显示本帮助

环境变量（优先于同名命令行参数）:
  GOPANEL_CONFIG      配置文件路径，默认 /etc/gopanel/config.toml
  GOPANEL_VERSION     置为 1 / true / yes / on 时等价 -version；
                      其余值（如 v5.4.0）用作「检查更新」的当前版本标记
  GOPANEL_PORT        管理后台监听端口，默认 12395，默认监听所有接口（0.0.0.0/::）
                      （等价写法 GOPANEL_SERVER_PORT / 配置文件 server.port）
  GOPANEL_ENV         运行模式 prod / dev（等价 GOPANEL_SYS_ENV / sys.env）
  GOPANEL_DB_TYPE     数据库类型 sqlite / mysql / mariadb / postgres，默认 sqlite（零外部依赖）
  GOPANEL_DB_HOST     数据库主机，可写 host:port（如 127.0.0.1:3306）
  GOPANEL_DB_PORT     数据库端口，仅在主机未带端口时生效（默认 3306 / 5432）
  GOPANEL_DB_USER     GOPANEL_DB_PASSWORD
  GOPANEL_DB_NAME     数据库名（等价 GOPANEL_DB_DATABASE；SQLite 用 GOPANEL_DB_PATH）
  GOPANEL_DB_DEBUG    SQL 调试日志 true / false
  GOPANEL_ENTRY       置为 1 / true / yes / on 时等价 -se（打印安全访问入口 URL）
  GOPANEL_ENTRY_RESET 置为 1 / true / yes / on 时等价 -sr（重置安全入口随机路径）
  GOPANEL_ENTRY_DISABLE 置为 1 / true / yes / on 时等价 -sd（关闭安全入口）
  GOPANEL_UPGRADE    置为 1 / true / yes / on 时等价 -upgrade（检查并下载）；
                      其余取值等价 -upgrade=<取值>（check / force / cancel / off）
                      （GOPANEL_UPGRADE_CHECK=on 等价 -upgrade=check）
  GOPANEL_RESET_PASSWORD 置为 1 / true / yes / on 时等价 -rp（重置为随机密码）；
                      其余取值等价 -rp=<取值>（纯密码或 用户名:密码）
  GOPANEL_RESET_SECURITY_CODE 置为 1 / true / yes / on 时等价 -rsc（清除宿主机
                      终端安全码）；其余取值等价 -rsc=<取值>（直接重置为该安全码）
  GOPANEL_BASE_URL    站点访问地址，如 https://panel.example.com（等价配置文件
                      server.site_url）：-se 打印入口 URL 时用它作前缀；安装完成后
                      打印访问地址时优先用它（域名 / 反代部署下网卡 IP 拼的地址不通）
  GOPANEL_LOG_LEVEL / GOPANEL_LOG_OUTPUT / GOPANEL_LOG_DIR   日志级别与输出

配置文件（/etc/gopanel/config.toml）键: server.port / db.type / db.host / db.database / sys.env 等
取值优先级（高 → 低）: 环境变量 > 命令行参数 > 配置文件 > 内置默认值
`
