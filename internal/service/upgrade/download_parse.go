// download_parse.go 下载结果校验、压缩包解包与版本解析。
//
// 发布附件自 v5.x 起一律是 `.tar.gz`（先压缩再上传，ISSUE #238），
// 包内是与附件同名的裸二进制。因此校验分两步：
//
//  1. 附件本身按 gzip 魔数判定，解出包内同名裸二进制（见 extractPackage）；
//  2. 裸二进制再走 verifyDownloaded（体积下限 + ELF 文件头）——
//     避免用错误页 / 空文件覆盖正在运行的程序。
package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// gzipMagic gzip 流的前两个字节
var gzipMagic = []byte{0x1f, 0x8b}

// maxUnpackSize 解包后裸二进制的体积上限（256MB）。
// 压缩包可被压得很小，此处兜住「解包出超大文件写满磁盘」的风险。
const maxUnpackSize = 256 << 20

// isGzip 按魔数判定目标文件是否为 gzip 流（不依赖扩展名，附件名可被镜像站改写）
func isGzip(path string) bool {
	// #nosec G304 -- 升级包路径来自下载落盘结果（安装目录内），非请求参数
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	header := make([]byte, 2)
	if _, err := io.ReadFull(file, header); err != nil {
		return false
	}
	return bytes.Equal(header, gzipMagic)
}

// extractPackage 把下载到的压缩包解出裸二进制，返回解出的临时文件路径。
//
// 只认「包内存在与附件同名（附件名去掉 .tar.gz）的普通文件」这一种形态：
// 发布产物就是如此打包的（见 scripts/cnb/build-binaries.sh），
// 找不到就判失败 —— 宁可让用户重试，也不把不确定的内容落成升级包。
func extractPackage(pkgPath, assetName string) (string, error) {
	// #nosec G304 -- 升级包路径来自下载落盘结果（安装目录内），非请求参数
	file, err := os.Open(pkgPath)
	if err != nil {
		return ``, fmt.Errorf(`打开升级包失败: %w`, err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return ``, fmt.Errorf(`升级包不是有效的 gzip 流: %w`, err)
	}
	defer func() { _ = gz.Close() }()
	want := strings.TrimSuffix(assetName, packageSuffix)
	dir := filepath.Dir(pkgPath)
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ``, fmt.Errorf(`读取升级包失败: %w`, err)
		}
		if !isRegularFile(header) || strings.Compare(filepath.Base(header.Name), want) != 0 {
			continue
		}
		out, writeErr := copyEntry(dir, header, reader)
		if writeErr != nil {
			return ``, writeErr
		}
		return out, nil
	}
	return ``, fmt.Errorf(`升级包内未找到 %s`, want)
}

// copyEntry 把包内单个条目写成本地临时文件并做二进制校验
func copyEntry(dir string, header *tar.Header, reader io.Reader) (string, error) {
	// 解压后的裸二进制通常比压缩包大数倍，体积以 tar 头为准（此时还没写任何字节）
	if err := ensureDiskSpace(dir, header.Size); err != nil {
		return ``, err
	}
	tmp, err := os.CreateTemp(dir, pendingFileName+`-unpack-*`)
	if err != nil {
		return ``, fmt.Errorf(`创建临时文件失败: %w`, err)
	}
	tmpPath := tmp.Name()
	written, copyErr := io.Copy(tmp, io.LimitReader(reader, maxUnpackSize+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`解包失败: %w`, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`写入解包文件失败: %w`, closeErr)
	}
	if written > maxUnpackSize {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`升级包内的 %s 体积超出上限，已拒绝`, filepath.Base(header.Name))
	}
	if err := verifyDownloaded(tmpPath, written); err != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`升级包内的 %s 不是有效的 Linux 可执行文件: %w`, filepath.Base(header.Name), err)
	}
	return tmpPath, nil
}

// isRegularFile 判断归档条目是否为普通文件。
// 旧式 '\0' 条目由 tar.Reader 在 Next 时归一化为 TypeReg（名字以 / 结尾归为目录），
// 见 archive/tar/reader.go，故无需再比较已废弃的 TypeRegA。
func isRegularFile(header *tar.Header) bool {
	return header.Typeflag == tar.TypeReg
}

// verifyDownloaded 裸二进制完整性校验：体积达到下限且文件头为 ELF，
// 避免用错误页 / 空文件覆盖正在运行的程序
func verifyDownloaded(path string, size int64) error {
	if size <= 0 {
		// 解包后的裸二进制体积由调用方未知，直接取磁盘实际大小
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}
	}
	if size > 0 && size < minBinarySize {
		return fmt.Errorf(`下载文件体积异常（%s），已拒绝作为升级包`, formatBytes(size))
	}
	// #nosec G304 -- 升级包路径来自下载落盘结果（安装目录内），非请求参数
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf(`读取升级包失败: %w`, err)
	}
	defer func() { _ = file.Close() }()
	header := make([]byte, 4)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf(`读取升级包文件头失败: %w`, err)
	}
	if header[0] != 0x7f || header[1] != 'E' || header[2] != 'L' || header[3] != 'F' {
		return fmt.Errorf(`下载内容不是有效的 Linux 可执行文件，已拒绝作为升级包`)
	}
	return nil
}

// versionFromURL 从下载地址中提取版本号（形如 .../download/v5.4.0/GoPanel-linux-amd64.tar.gz）
func versionFromURL(url string) string {
	parts := strings.Split(url, `/`)
	for i, part := range parts {
		if strings.Compare(part, `download`) == 0 && i+1 < len(parts) {
			return Normalize(parts[i+1])
		}
	}
	return ``
}

// formatBytes 字节数转可读文本
func formatBytes(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf(`%d B`, size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{`KB`, `MB`, `GB`, `TB`}
	if exp >= len(units) {
		exp = len(units) - 1
	}
	return fmt.Sprintf(`%.1f %s`, float64(size)/float64(div), units[exp])
}
