// syscmd.go 系统设置域的命令执行工具。
//
// hostnamectl / timedatectl / date 等系统命令统一走这里；函数为包级变量
// 以便单元测试注入（守护类操作只在 Linux root 环境可用，逻辑需可离线测试）。
package settings

import (
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

var (
	// sysLookPath 查找可执行文件（等价 command -v，未找到返回空串）
	sysLookPath = gcsexec.LookPath
	// sysRun 执行系统命令（带超时），返回合并输出与错误
	sysRun = func(name string, args ...string) (string, error) {
		res := gcsexec.Run(15, name, args...)
		if res.Err != nil {
			return res.Output, gcsexec.ErrorWithOutput(res.Err, res.Output)
		}
		return res.Output, nil
	}
)
