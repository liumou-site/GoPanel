// snapshot.go 全量档的数据库快照：导出时落盘、导入时解出。
package assetpack

import (
	"fmt"
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// DBEntry 数据库快照在包内的固定条目名（导入时按名识别）。
const DBEntry = `database/gopanel.db`

// NormalizeScope 归一化导出范围（未知值一律按「仅资产」处理）。
func NormalizeScope(scope string) string {
	if strings.Compare(scope, assetpack.ScopeFull) == 0 {
		return assetpack.ScopeFull
	}
	return assetpack.ScopeAssets
}

// snapshotAssets 为「全量」档导出数据库快照。
// 快照落在库文件同目录（store 层决定），调用方负责在打包完成后删除。
func snapshotAssets() (*assetpack.DatabaseDump, error) {
	if err := store.SnapshotSupported(); err != nil {
		return nil, err
	}
	path, err := store.SnapshotSQLite()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf(`读取数据库快照失败: %v`, err)
	}
	return &assetpack.DatabaseDump{
		Driver:   `sqlite`,
		FileName: DBEntry,
		Bytes:    info.Size(),
		TmpPath:  path,
	}, nil
}

// HasSnapshot 包内是否带数据库快照（全量档）。
func HasSnapshot(pkg *assetpack.Package) bool {
	return pkg != nil && pkg.Database != nil && strings.Compare(pkg.Database.FileName, ``) != 0
}
