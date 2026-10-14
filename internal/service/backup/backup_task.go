// backup_task.go 全量数据导入 / 导出的后台任务化。
//
// 为什么不走同步请求：导出要把整个 data/（可能上百 MB，上限 1GB）在内存里
// 打成 ZIP，导入要接收同量级的上传包再逐条解压 —— 两者都远超前端 15 秒的
// 请求超时，同步接口在数据稍大时**必然**失败（而且是「前端先超时、服务端
// 还在跑」的假失败：用户以为没成功，实际数据已经在改）。
//
// 现在的形态，与任务中心其它任务一致：
//
//   - 导出：创建任务（TypeData / OperateBackupExport）→ 后台把 ZIP 写到
//     data/task-artifact/<任务ID>_backup.zip → 前端轮询任务状态，
//     任务成功后调下载接口取包（产物保留 24 小时）。
//   - 导入：创建任务（OperateBackupImport）→ 上传流直接落临时文件 →
//     后台任务解压覆盖 → 完成后提示重启面板生效。
//
// 日志走任务日志文件（internal/service/tasklog，<任务ID>_data.task）：
// 逐目录打印进度，前端读该文件即可实时看到「正在打包哪个目录」。
package backup

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
	taskartifact "cnb.cool/liumou_site/Panel/GoPanel/internal/service/taskartifact"
)

// ExportExt 导出产物的文件后缀（下载接口与产物路径共用）
const ExportExt = `zip`

// ErrNothingToArchive 没有任何可导出的内容（工作目录里既无 data/ 也无配置）
var ErrNothingToArchive = fmt.Errorf(`没有可导出的数据`)

// ExportTask 创建导出后台任务，立即返回任务 ID。
// 同一时间只允许一个导出任务（产物与文件名按任务 ID 区分，但导出要遍历整个
// data/，并发跑纯属互相拖慢 IO，用固定 ResourceUuid 防重入）。
func ExportTask() (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeData,
		Operate:      taskdata.OperateExport,
		Name:         `导出全量数据`,
		ResourceUuid: `backup-export`,
		ForceStop:    true, // 无害任务：终止只留下半个产物文件
	}, tasksvc.Step{Name: `打包数据目录`, Fn: stepExport})
}

// ImportTask 创建导入后台任务，立即返回任务 ID。
//
// srcPath 是上传包落下的临时文件路径 —— 它随任务同生命周期：任务结束时
// （无论成功 / 失败 / 取消）由 OnFinish 回调删除，请求方不要自己删
// （请求一返回就删会让后台任务读不到包）。
func ImportTask(srcPath string) (string, error) {
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeData,
		Operate:      taskdata.OperateImport,
		Name:         `导入全量数据`,
		ResourceUuid: `backup-import`,
		// 导入中途终止会留下「一半新一半旧」的数据，不允许强杀
		ForceStop: false,
		OnFinish: func(*taskdata.Task) {
			// 上传包可能几百 MB，任务一结束就回收，不留垃圾
			_ = os.Remove(srcPath)
		},
	}, tasksvc.Step{Name: `解压覆盖数据`, Fn: stepImport(srcPath)})
	if err != nil {
		_ = os.Remove(srcPath)
		return ``, err
	}
	return id, nil
}

// stepExport 把 data/ 与 config/config.toml 打包进产物文件（流式写盘，不占内存）
func stepExport(ctx context.Context, r *tasksvc.Runner) error {
	wd, err := workDir()
	if err != nil {
		return err
	}
	out, err := taskartifact.Create(r.TaskID(), taskdata.TypeData, ExportExt)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	r.Logf(`打包根目录：%s`, wd)
	zw := zip.NewWriter(out)
	var total int64
	packed := 0
	addFile := func(rel string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		abs := filepath.Join(wd, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // 可选文件缺失跳过
			}
			return err
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return nil
		}
		// #nosec G304 -- 路径来自 workDir + 相对路径拼接（见上方 abs 构造）
		f, err := os.Open(abs)
		if err != nil {
			return fmt.Errorf(`读取 %s 失败: %v`, rel, err)
		}
		defer func() { _ = f.Close() }()
		w, err := zw.Create(rel)
		if err != nil {
			return err
		}
		n, err := io.Copy(w, f)
		if err != nil {
			return fmt.Errorf(`打包 %s 失败: %v`, rel, err)
		}
		total += n
		packed++
		// 逐个文件写日志：前端读任务日志文件即可看到实时进度
		r.Logf(`已打包 %s（%s）`, rel, humanSize(n))
		return nil
	}

	if err := addFile(`config/config.toml`); err != nil {
		return err
	}
	dataRoot := filepath.Join(wd, `data`)
	if err := filepath.WalkDir(dataRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(wd, path)
		if relErr != nil {
			return relErr
		}
		return addFile(filepath.ToSlash(rel))
	}); err != nil {
		return fmt.Errorf(`遍历 data 目录失败: %v`, err)
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if packed == 0 {
		_ = taskartifact.Remove(r.TaskID(), taskdata.TypeData, ExportExt)
		return ErrNothingToArchive
	}
	r.SetResult(`已导出 %d 个文件（%s），可在任务中心下载`, packed, humanSize(total))
	r.Logf(`打包完成：%d 个文件，共 %s`, packed, humanSize(total))
	return nil
}

// stepImport 解压上传包覆盖工作目录（逐条做 zip slip 防护）
func stepImport(srcPath string) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		wd, err := workDir()
		if err != nil {
			return err
		}
		// #nosec G304 -- srcPath 来自服务端落盘的临时文件路径（非用户直传）
		f, err := os.Open(srcPath)
		if err != nil {
			return fmt.Errorf(`打开上传包失败: %v`, err)
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if info.Size() > ImportMaxBytes {
			return fmt.Errorf(`导入包过大（上限 %d 字节）`, ImportMaxBytes)
		}
		zr, err := zip.NewReader(f, info.Size())
		if err != nil {
			return fmt.Errorf(`不是有效的 ZIP 文件: %v`, err)
		}
		r.Logf(`上传包大小：%s，共 %d 个条目`, humanSize(info.Size()), len(zr.File))
		restored := 0
		for i, entry := range zr.File {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := restoreOne(wd, entry); err != nil {
				return err
			}
			restored++
			// 条目多时逐条打日志会刷屏：按百分位打点
			if len(zr.File) <= 20 || i%(len(zr.File)/20+1) == 0 {
				r.Logf(`已恢复 %d/%d：%s`, i+1, len(zr.File), entry.Name)
			}
		}
		r.SetResult(`已恢复 %d 个条目，重启面板后生效`, restored)
		r.Logf(`导入完成：%d 个条目（重启面板后生效）`, restored)
		return nil
	}
}

// restoreOne 恢复单个 ZIP 条目（越界条目直接拒绝）
func restoreOne(wd string, entry *zip.File) error {
	rel := filepath.ToSlash(entry.Name)
	abs := filepath.Join(wd, filepath.FromSlash(rel))
	clean := filepath.Clean(abs)
	wdClean := filepath.Clean(wd)
	if clean != wdClean && !strings.HasPrefix(clean, wdClean+string(os.PathSeparator)) {
		return fmt.Errorf(`非法条目（越界）: %s`, entry.Name)
	}
	if entry.FileInfo().IsDir() {
		if err := os.MkdirAll(clean, 0o750); err != nil {
			return fmt.Errorf(`创建目录失败: %v`, err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o750); err != nil {
		return fmt.Errorf(`创建目录失败: %v`, err)
	}
	rc, err := entry.Open()
	if err != nil {
		return fmt.Errorf(`打开条目失败: %v`, err)
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(clean, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf(`写入文件失败: %v`, err)
	}
	if _, err := io.Copy(out, io.LimitReader(rc, ImportMaxBytes)); err != nil {
		_ = out.Close()
		return fmt.Errorf(`解压写入失败: %v`, err)
	}
	return out.Close()
}

// humanSize 人类可读的字节数
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), "KMGTPE"[exp])
}
