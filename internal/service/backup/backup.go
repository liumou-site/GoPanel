// backup 全量数据导出/导入：把面板运行期数据（sqlite 库 + 上传/证书等）
// 与配置文件打包为 ZIP，供跨机迁移 / 重装恢复。
//
// 打包内容（相对进程工作目录，即 systemd WorkingDirectory）：
//   - data/                 整个运行期数据目录（sqlite db、证书、上传、日志等）
//   - config/config.toml    面板配置（不存在则跳过）
//
// 导入时逐条做路径越界校验（zip slip 防护），解压后需重启面板生效。
//
// ⚠️ 导出与导入**只能经后台任务**（见 backup_task.go）：两者都要处理整个
// data/（上限 1GB），远超前端 15 秒的请求超时。这里刻意不提供同步版本 ——
// 留一份「看起来能用」的同步实现，迟早会有人接上去，然后在大数据量下
// 复现同一个故障（前端报超时、服务端还在改数据）。
package backup

import (
	"fmt"
	"os"
	"time"
)

// ExportMaxBytes 导出包大小上限（1GB），防止异常数据撑爆磁盘。
const ExportMaxBytes = 1 << 30

// ImportMaxBytes 导入包大小上限（1GB）。
const ImportMaxBytes = 1 << 30

// workDir 面板运行期工作目录（systemd WorkingDirectory=安装目录）。
// 导出与导入都以它为根：路径一律相对工作目录解析。
func workDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return ``, fmt.Errorf(`获取工作目录失败: %v`, err)
	}
	return wd, nil
}

// ArchiveName 导出包文件名（含时间戳）。
func ArchiveName() string {
	return fmt.Sprintf(`gopanel-data-%s.zip`, time.Now().Format(`20060102-150405`))
}
