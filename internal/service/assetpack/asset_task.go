// asset_task.go 导入导出的后台任务化。
//
// 为什么不走同步请求：全量档要打包整个 SQLite 库与配置，动辄几百 MB，
// 远超前端 15 秒的请求超时 —— 同步跑必然「前端先超时、服务端还在写」，
// 用户以为失败了，实际数据已经变了。
//
// 形态与任务中心其它任务一致：
//
//	POST /assetpack/export    创建导出任务 → 返回 task_id
//	GET  /assetpack/download  任务成功后凭 ID 下载 JSON / ZIP
//	POST /assetpack/import    上传包落临时文件 → 创建导入任务 → 返回 task_id
//
// 产物沿用 <任务ID>_data.<后缀> 的命名（复用任务产物目录的 24 小时回收）。
package assetpack

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	taskartifact "cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
)

// 导出产物后缀：仅资产档是单份 JSON，全量档是 ZIP（资产 JSON + 库快照 + 配置）。
const (
	ExtJSON = `json`
	ExtZip  = `zip`
)

// ExportExt 导出产物后缀（下载接口与产物路径共用）。
func ExportExt(scope string) string {
	if strings.Compare(NormalizeScope(scope), assetpack.ScopeFull) == 0 {
		return ExtZip
	}
	return ExtJSON
}

// ExportTask 创建导出后台任务，立即返回任务 ID。
// allowFull 为 false 时禁止全量档（仅管理员可导出整库快照）。
func ExportTask(scope string, allowFull bool) (string, error) {
	scope = NormalizeScope(scope)
	name := `导出资产`
	if strings.Compare(scope, assetpack.ScopeFull) == 0 {
		name = `导出全量数据`
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeData,
		Operate:      taskdata.OperateExport,
		Name:         name,
		ResourceUuid: `asset-export`,
		ForceStop:    true, // 无害任务：终止只留下半个产物文件
	}, tasksvc.Step{Name: `打包`, Fn: stepExport(scope, allowFull)})
}

// ImportTask 创建导入后台任务，立即返回任务 ID。
// srcPath 是上传包落下的临时文件，随任务生命周期删除（调用方别自己删）。
func ImportTask(srcPath string, allowFull bool) (string, error) {
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeData,
		Operate:      taskdata.OperateImport,
		Name:         `导入数据`,
		ResourceUuid: `asset-import`,
		// 导入中途终止会留下「一半新一半旧」的数据，不允许强杀
		ForceStop: false,
		OnFinish: func(*taskdata.Task) {
			_ = os.Remove(srcPath) // 上传包可能几百 MB，任务一结束就回收
		},
	}, tasksvc.Step{Name: `导入数据`, Fn: stepImport(srcPath, allowFull)})
	if err != nil {
		_ = os.Remove(srcPath)
		return ``, err
	}
	return id, nil
}

// stepExport 导出：仅资产写单份 JSON，全量打包成 ZIP。
func stepExport(scope string, allowFull bool) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.Compare(scope, assetpack.ScopeFull) == 0 && !allowFull {
			return fmt.Errorf(`全量数据导出仅管理员可操作`)
		}
		pkg, err := New().Export(scope)
		if err != nil {
			return fmt.Errorf(`导出资产失败: %v`, err)
		}
		if pkg.Database != nil && strings.Compare(pkg.Database.TmpPath, ``) != 0 {
			defer func() { _ = os.Remove(pkg.Database.TmpPath) }()
		}
		raw, err := json.MarshalIndent(pkg, ``, `  `)
		if err != nil {
			return fmt.Errorf(`序列化导出包失败: %v`, err)
		}
		ext := ExportExt(scope)
		out, err := taskartifact.Create(r.TaskID(), taskdata.TypeData, ext)
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()
		if strings.Compare(ext, ExtJSON) == 0 {
			if _, err := out.Write(raw); err != nil {
				return fmt.Errorf(`写入导出文件失败: %v`, err)
			}
			r.SetResult(`已导出 %d 个分区的资产，可在任务中心下载`, len(pkg.Assets))
			return nil
		}
		if err := writeFullPackage(out, raw, pkg); err != nil {
			_ = taskartifact.Remove(r.TaskID(), taskdata.TypeData, ext)
			return err
		}
		r.SetResult(`已导出全量数据（含数据库快照），可在任务中心下载`)
		return nil
	}
}

// writeFullPackage 把资产 JSON、库快照与配置文件写进 ZIP（快照流式拷贝，不占内存）。
func writeFullPackage(out *os.File, raw []byte, pkg *assetpack.Package) error {
	zw := zip.NewWriter(out)
	w, err := zw.Create(`assets.json`)
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf(`写入资产记录失败: %v`, err)
	}
	if pkg.Database != nil && strings.Compare(pkg.Database.TmpPath, ``) != 0 {
		if err := addFileToZip(zw, pkg.Database.TmpPath, pkg.Database.FileName); err != nil {
			return err
		}
	}
	// 配置文件是可选内容：安装目录可能尚未生成配置，缺失就跳过
	if cfg := storeConfigFile(); strings.Compare(cfg, ``) != 0 {
		if err := addFileToZip(zw, cfg, `config/config.toml`); err != nil {
			return err
		}
	}
	return zw.Close()
}

// addFileToZip 把单个文件按指定条目名写入 ZIP。
func addFileToZip(zw *zip.Writer, src, name string) error {
	f, err := os.Open(src) // #nosec G304 -- 路径来自配置与自身导出流程
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf(`读取 %s 失败: %v`, name, err)
	}
	defer func() { _ = f.Close() }()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, f); err != nil {
		return fmt.Errorf(`打包 %s 失败: %v`, name, err)
	}
	return nil
}
