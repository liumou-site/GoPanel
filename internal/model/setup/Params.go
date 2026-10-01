// Package setup 安装向导域的数据结构定义。
//
// 三文件分块：
//   - Params.go    领域参数（无落库实体）
//   - Responses.go 读操作响应体（出参）
//   - model.go     包说明
//
// 数据库连接已由启动阶段（配置文件 / GOPANEL_DB_* 环境变量）接管，
// 安装向导仅剩管理员账号设置（POST /setup/admin），接口请求体由
// handler/setup 的本地结构承担，本域不重复定义写操作类型。
package setup
