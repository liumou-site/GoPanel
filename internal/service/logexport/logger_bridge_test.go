// logger_bridge_test.go 测试内切换日志目录的桥接（生产代码不需要这段胶水）。
package logexport

import (
	"os"
	"path/filepath"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

const loggerEnvLogDir = logger.EnvLogDir

// loggerReload 让 logger 按新的 GOPANEL_LOG_DIR 重新探测目录。
func loggerReload() { logger.Init() }

// loggerSandboxDir 把 logger 的初始落点挪到临时目录，返回清理函数（测试沙箱用）。
// 只设环境变量、不调 SetLogDir：显式值优先级更高，会把用例里切换的
// GOPANEL_LOG_DIR 反过来盖掉，后续用例就都跑在沙箱里了。
func loggerSandboxDir(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return func() {}, err
	}
	prev, had := os.LookupEnv(loggerEnvLogDir)
	if err := os.Setenv(loggerEnvLogDir, dir); err != nil {
		return func() {}, err
	}
	logger.Init()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return func() {}, err
	}
	for _, e := range entries {
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return func() {}, err
		}
	}
	return func() {
		if had {
			_ = os.Setenv(loggerEnvLogDir, prev)
			return
		}
		_ = os.Unsetenv(loggerEnvLogDir)
	}, nil
}
