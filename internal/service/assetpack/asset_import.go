// asset_import.go 导入任务步骤：解包后落库，把过程写进任务日志。
package assetpack

import (
	"context"
	"fmt"
	"path/filepath"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// stepImport 导入：先解包，再落库（全量档额外覆盖库文件）。
func stepImport(srcPath string, allowFull bool) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		pkg, cleanup, err := LoadPackage(srcPath, filepath.Dir(srcPath))
		if err != nil {
			return err
		}
		defer cleanup()
		if pkg.Database != nil && !allowFull {
			return fmt.Errorf(`全量数据包包含数据库快照，仅管理员可导入`)
		}
		r.Logf(`导入包范围：%s（%d 个分区）`, NormalizeScope(pkg.Scope), len(pkg.Assets))
		report, err := New().Import(pkg, &assetpack.ImportOptions{Overwrite: true})
		if err != nil {
			return fmt.Errorf(`导入失败: %v`, err)
		}
		if !report.Ok {
			return fmt.Errorf(`引用校验未通过（%d 处缺失），未写入任何数据`, len(report.Issues))
		}
		for _, st := range report.Sections {
			if st.Created+st.Updated+st.Skipped == 0 {
				continue
			}
			r.Logf(`%s：新增 %d、更新 %d、跳过 %d`, st.Key, st.Created, st.Updated, st.Skipped)
		}
		if report.Restarted {
			r.SetResult(`全量数据已覆盖，导入前数据备份在 %s，请重启面板生效`, report.BackupPath)
			return nil
		}
		r.SetResult(`导入完成：新增 / 更新 %d 条资产`, countChanged(report))
		return nil
	}
}

// countChanged 统计新增 + 更新条数。
func countChanged(report *assetpack.Report) int {
	n := 0
	for _, st := range report.Sections {
		n += st.Created + st.Updated
	}
	return n
}
