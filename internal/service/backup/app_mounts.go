// app_mounts.go 从应用 compose 解析「工作目录之外」的绝对 bind 挂载。
//
// 应用工作目录内的相对挂载（./data:/...）随工作目录整包入档，无需单独处理；
// 这里只收集绝对路径 bind 且位于工作目录之外的挂载源，恢复时按原路径还原。
package backup

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// appExternalMounts 解析 compose.yaml，返回工作目录之外的 bind 挂载源路径
// （已过滤不存在 / named volume / 工作目录内路径）。
func appExternalMounts(workDirAbs string) []string {
	data, err := os.ReadFile(filepath.Join(workDirAbs, `compose.yaml`)) // #nosec G304 -- 应用工作目录固定文件
	if err != nil {
		return nil
	}
	var doc struct {
		Services map[string]struct {
			Volumes []interface{} `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	seen := map[string]bool{}
	mounts := make([]string, 0, 4)
	for _, svc := range doc.Services {
		for _, raw := range svc.Volumes {
			src := bindMountSource(raw)
			if strings.Compare(src, ``) == 0 || seen[src] {
				continue
			}
			seen[src] = true
			if isExternalMountSource(src, workDirAbs) {
				mounts = append(mounts, src)
			}
		}
	}
	return mounts
}

// bindMountSource 提取挂载条目的宿主机源路径（长语法用 source 字段）。
func bindMountSource(raw interface{}) string {
	switch v := raw.(type) {
	case string:
		parts := strings.Split(v, `:`)
		if len(parts) < 2 {
			return `` // 匿名卷（仅容器路径）
		}
		return strings.TrimSpace(parts[0])
	case map[string]interface{}:
		if typ, _ := v["type"].(string); strings.Compare(typ, `volume`) == 0 || strings.Compare(typ, `tmpfs`) == 0 {
			return ``
		}
		src, _ := v["source"].(string)
		if strings.Compare(src, ``) == 0 {
			src, _ = v["src"].(string)
		}
		return strings.TrimSpace(src)
	}
	return ``
}

// isExternalMountSource 判断源路径是否为「工作目录之外」的真实目录：
// 绝对路径、存在、不在工作目录内（含前缀判断防逃逸）。
func isExternalMountSource(src, workDirAbs string) bool {
	if !filepath.IsAbs(src) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(src)
	if err != nil {
		return false
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return false
	}
	if strings.Compare(resolved, workDirAbs) == 0 || strings.HasPrefix(resolved, workDirAbs+string(filepath.Separator)) {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && info != nil && info.IsDir()
}
