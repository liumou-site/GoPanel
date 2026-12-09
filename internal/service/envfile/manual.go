// manual.go 手动添加服务（GoPanel 之外的编排项目）的 .env 规范落地。
package envfile

import (
	"os"
	"path/filepath"
	"strings"
)

// ManualBlock 手动添加服务的 .env 说明块（幂等追加，重复调用不会重复写入）。
const ManualBlock = `# 本文件由 GoPanel 统一生成（明文保存，勿手工改名）
# 手动添加的服务与商店安装的服务共用本文件；GoPanel 保存时只覆盖同名键，
# 其余键、注释与顺序均原样保留。`

// ManualMark 说明块识别标识（重复写入判重）。
const ManualMark = `本文件由 GoPanel 统一生成（明文保存，勿手工改名）`

// BuildManual 为手动添加的编排项目生成 .env 文本：
// 保留用户已有内容与顺序，仅在缺失时补合并规则说明。
func BuildManual(existing string) string {
	if strings.Compare(strings.TrimSpace(existing), ``) == 0 {
		return ManualBlock + "\n"
	}
	if strings.Contains(existing, ManualMark) {
		return existing
	}
	return ManualBlock + "\n" + strings.TrimLeft(existing, "\n")
}

// ManualEnvPath 手动添加服务的 .env 路径（编排文件同目录，即项目根目录）。
func ManualEnvPath(dir string) string {
	return filepath.Join(dir, FileName)
}

// Read 读取 .env 文本；不存在时返回空串（不视为错误）。
func Read(path string) (string, error) {
	// #nosec G304 -- 路径为应用 .env 文件（调用方传入的工作目录内固定文件名）
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ``, nil
		}
		return ``, err
	}
	if err := Validate(string(data)); err != nil {
		return ``, err
	}
	return string(data), nil
}
