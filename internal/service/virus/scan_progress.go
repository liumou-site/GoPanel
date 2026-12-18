package virus

import (
	"context"
	"io/fs"
	"path/filepath"
)

// countScanCandidates 预遍历统计本次扫描的待检文件数，供任务进度条折算百分比。
// 统计口径与 scanStep 的遍历一致（排除目录 / 非普通文件 / 超限文件）；遍历失败
// 只跳过该项，不阻断随后真正的扫描流程。
func countScanCandidates(ctx context.Context, target string, limit int64) int {
	total := 0
	_ = filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if d.IsDir() {
			for _, prefix := range excludedDirs() {
				if path == prefix {
					return fs.SkipDir
				}
			}
			if path == panelVirusDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > limit {
			return nil
		}
		total++
		return nil
	})
	return total
}
