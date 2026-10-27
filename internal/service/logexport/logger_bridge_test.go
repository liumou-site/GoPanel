// logger_bridge_test.go 测试内切换日志目录的桥接（生产代码不需要这段胶水）。
package logexport

import logger "cnb.cool/liumou178/GoPanel/internal/log"

const loggerEnvLogDir = logger.EnvLogDir

// loggerReload 让 logger 按新的 GOPANEL_LOG_DIR 重新探测目录。
func loggerReload() { logger.Init() }
