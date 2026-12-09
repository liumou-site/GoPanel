// asset_package.go 导入文件的解析：按魔数识别 JSON / ZIP，解出资产记录
// （可选库快照）供导入步骤使用。
package assetpack

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/util"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// maxPackageSize 单个包的大小上限（1GB），防止异常数据撑爆磁盘。
const maxPackageSize = 1 << 30

// LoadPackage 读取用户上传的包（JSON 或 ZIP），返回解析后的包与清理函数。
// tmpDir 用于解出 ZIP 内的库快照（与上传文件同目录，生命周期一致）。
func LoadPackage(src, tmpDir string) (*assetpack.Package, func(), error) {
	info, err := os.Stat(src)
	if err != nil {
		return nil, func() {}, fmt.Errorf(`读取上传包失败: %v`, err)
	}
	if info.Size() > maxPackageSize {
		return nil, func() {}, fmt.Errorf(`导入包过大（上限 %d 字节）`, maxPackageSize)
	}
	// ZIP 按魔数识别：用户把 JSON 存成 .zip、或把 ZIP 传成 .json 都常见，
	// 靠后缀判断迟早错判，魔数是唯一可靠依据。
	if !isZip(src) {
		pkg, err := loadJSON(src)
		return pkg, func() {}, err
	}
	return loadZip(src, tmpDir)
}

// isZip 读文件头判断是否为 ZIP（PK\x03\x04）。
func isZip(path string) bool {
	f, err := os.Open(path) // #nosec G304 -- 上传包路径由服务端生成
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 4)
	if n, _ := io.ReadFull(f, head); n < 4 {
		return false
	}
	return head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04
}

// loadJSON 从单份 JSON 读取包。
func loadJSON(path string) (*assetpack.Package, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- 上传包路径由服务端生成
	if err != nil {
		return nil, fmt.Errorf(`读取导入包失败: %v`, err)
	}
	pkg := &assetpack.Package{}
	if err := json.Unmarshal(raw, pkg); err != nil {
		return nil, fmt.Errorf(`导入包不是合法 JSON: %v`, err)
	}
	if strings.Compare(pkg.Kind, assetpack.PackageKind) != 0 {
		return nil, fmt.Errorf(`非法的导入包：kind 应为 %q`, assetpack.PackageKind)
	}
	return pkg, nil
}

// loadZip 从全量 ZIP 读取包：assets.json + 库快照（+ 可选配置文件）。
func loadZip(path, tmpDir string) (*assetpack.Package, func(), error) {
	cleanup := func() {}
	f, err := os.Open(path) // #nosec G304 -- 上传包路径由服务端生成
	if err != nil {
		return nil, cleanup, fmt.Errorf(`打开导入包失败: %v`, err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, cleanup, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, cleanup, fmt.Errorf(`不是有效的 ZIP 包: %v`, err)
	}
	pkg := &assetpack.Package{}
	var cleanupPaths []string
	drop := func() {
		for _, p := range cleanupPaths {
			_ = os.Remove(p)
		}
	}
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		switch {
		case strings.Compare(entry.Name, `assets.json`) == 0:
			raw, err := readEntry(entry)
			if err != nil {
				drop()
				return nil, cleanup, err
			}
			if err := json.Unmarshal(raw, pkg); err != nil {
				drop()
				return nil, cleanup, fmt.Errorf(`assets.json 解析失败: %v`, err)
			}
		case strings.HasPrefix(entry.Name, `database/`):
			tmp, err := extractEntry(entry, tmpDir)
			if err != nil {
				drop()
				return nil, cleanup, err
			}
			cleanupPaths = append(cleanupPaths, tmp)
			pkg.Database = &assetpack.DatabaseDump{
				Driver:   `sqlite`,
				FileName: entry.Name,
				Bytes:    util.ToInt64FromUint64(entry.UncompressedSize64),
				TmpPath:  tmp,
			}
		}
	}
	if strings.Compare(pkg.Kind, assetpack.PackageKind) != 0 {
		drop()
		return nil, cleanup, fmt.Errorf(`非法的导入包：缺少 assets.json 或 kind 不匹配`)
	}
	if pkg.Database != nil {
		pkg.Scope = assetpack.ScopeFull
		if err := store.SnapshotSupported(); err != nil {
			drop()
			return nil, cleanup, fmt.Errorf(`当前数据库不支持整库恢复: %v`, err)
		}
	}
	return pkg, drop, nil
}

// readEntry 读取 ZIP 条目内容（限长，防止 zip bomb）。
func readEntry(entry *zip.File) ([]byte, error) {
	rc, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf(`打开条目失败: %v`, err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, maxPackageSize))
	if err != nil {
		return nil, fmt.Errorf(`读取条目 %s 失败: %v`, entry.Name, err)
	}
	return raw, nil
}

// extractEntry 把 ZIP 条目解到临时文件，返回临时文件路径。
func extractEntry(entry *zip.File, tmpDir string) (string, error) {
	if entry.UncompressedSize64 > maxPackageSize {
		return ``, fmt.Errorf(`包内条目 %s 过大`, entry.Name)
	}
	rc, err := entry.Open()
	if err != nil {
		return ``, fmt.Errorf(`打开条目失败: %v`, err)
	}
	defer func() { _ = rc.Close() }()
	tmp, err := os.CreateTemp(tmpDir, `gopanel-restore-*.db`)
	if err != nil {
		return ``, fmt.Errorf(`创建临时文件失败: %v`, err)
	}
	path := tmp.Name()
	if _, err := io.Copy(tmp, io.LimitReader(rc, maxPackageSize)); err != nil {
		_ = tmp.Close()
		_ = os.Remove(path)
		return ``, fmt.Errorf(`解包 %s 失败: %v`, entry.Name, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(path)
		return ``, fmt.Errorf(`保存 %s 失败: %v`, entry.Name, err)
	}
	return path, nil
}

// storeConfigFile 面板配置文件路径（缺失时返回空串）。
func storeConfigFile() string {
	p := store.ConfigFilePath()
	if _, err := os.Stat(p); err != nil {
		return ``
	}
	return p
}
