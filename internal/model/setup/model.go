// model.go 安装向导域的领域说明。
//
// 安装流程：管理员账号设置（POST /setup/admin）→ 完成安装。
// 数据库连接与建表已由启动阶段（config.toml / GOPANEL_DB_* 环境变量）接管。
package setup
