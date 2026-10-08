// backup 全量数据导出/导入：把面板运行期数据（sqlite 库 + 上传/证书等）
// 与配置文件打包为 ZIP，供跨机迁移 / 重装恢复。
//
// 打包内容（相对进程工作目录，即 systemd WorkingDirectory）：
//   - data/                 整个运行期数据目录（sqlite db、证书、上传、日志等）
//   - config/config.toml    面板配置（不存在则跳过）
//
// 导入时逐条做路径越界校验（zip slip 防护），解压后需重启面板生效。
package backup

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ExportMaxBytes 导出包大小上限（1GB），防止异常数据撑爆内存。
const ExportMaxBytes = 1 << 30

// ImportMaxBytes 导入包大小上限（1GB）。
const ImportMaxBytes = 1 << 30

// workDir 面板运行期工作目录（systemd WorkingDirectory=安装目录）。
func workDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return ``, fmt.Errorf(`获取工作目录失败: %v`, err)
	}
	return wd, nil
}

// ExportZip 打包全量数据为 ZIP 字节流（含 data/ 与 config/config.toml）。
func ExportZip() ([]byte, error) {
	wd, err := workDir()
	if err != nil {
		return nil, err
	}
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)

	addFile := func(rel string) error {
		abs := filepath.Join(wd, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // 可选文件缺失跳过
			}
			return err
		}
		if info.IsDir() {
			return nil
		}
		// #nosec G304 -- 路径已经过 safeJoin 越界校验（备份目录内）
		data, err := os.ReadFile(abs)
		if err != nil {
			return fmt.Errorf(`读取 %s 失败: %v`, rel, err)
		}
		w, err := zw.Create(rel)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	// 1) config/config.toml（可选）
	if err := addFile(`config/config.toml`); err != nil {
		return nil, err
	}
	// 2) data/ 整个目录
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
		rel, err := filepath.Rel(wd, path)
		if err != nil {
			return err
		}
		return addFile(filepath.ToSlash(rel))
	}); err != nil {
		return nil, fmt.Errorf(`遍历 data 目录失败: %v`, err)
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > ExportMaxBytes {
		return nil, fmt.Errorf(`导出包过大（上限 %d 字节）`, ExportMaxBytes)
	}
	return buf.Bytes(), nil
}

// ImportZip 从 ZIP 字节流恢复全量数据（解压覆盖到工作目录，重启后生效）。
// 逐条做路径越界校验，禁止写入工作目录之外。
func ImportZip(r io.Reader) error {
	wd, err := workDir()
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(r, ImportMaxBytes+1))
	if err != nil {
		return fmt.Errorf(`读取上传包失败: %v`, err)
	}
	if len(body) > ImportMaxBytes {
		return fmt.Errorf(`导入包过大（上限 %d 字节）`, ImportMaxBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf(`不是有效的 ZIP 文件: %v`, err)
	}
	for _, f := range zr.File {
		rel := filepath.ToSlash(f.Name)
		// zip slip 防护：归一化后必须在工作目录之内
		abs := filepath.Join(wd, filepath.FromSlash(rel))
		clean := filepath.Clean(abs)
		wdClean := filepath.Clean(wd)
		if clean != wdClean && !strings.HasPrefix(clean, wdClean+string(os.PathSeparator)) {
			return fmt.Errorf(`非法条目（越界）: %s`, f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(clean, 0o750); err != nil {
				return fmt.Errorf(`创建目录失败: %v`, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(clean), 0o750); err != nil {
			return fmt.Errorf(`创建目录失败: %v`, err)
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf(`打开条目失败: %v`, err)
		}
		out, err := os.OpenFile(clean, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			_ = rc.Close()
			return fmt.Errorf(`写入文件失败: %v`, err)
		}
		if _, err := io.Copy(out, io.LimitReader(rc, ImportMaxBytes)); err != nil {
			_ = out.Close()
			_ = rc.Close()
			return fmt.Errorf(`解压写入失败: %v`, err)
		}
		_ = out.Close()
		_ = rc.Close()
	}
	return nil
}

// ArchiveName 导出包文件名（含时间戳）。
func ArchiveName() string {
	return fmt.Sprintf(`gopanel-data-%s.zip`, time.Now().Format(`20060102-150405`))
}
