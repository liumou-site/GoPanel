// waf_rules.go OWASP CRS 规则集安装 / 状态。
//
// CRS（Core Rule Set）是 WAF 的通用攻击检测规则集（SQLi / XSS / RCE / LFI /
// 爬虫 / 协议违规等）。安装 = 下载官方 tar.gz 发布包解压到 data/waf/crs/，
// 并把 crs-setup.conf.example 复制为 crs-setup.conf（面板全局规则 Include 引用）。
package waf

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// crsRelease 当前收录的 CRS 版本（固定版本保证下载源稳定；升级改这里即可）。
const crsRelease = `4.13.0`

// crsDownloadURL CRS 发布包下载地址。
func crsDownloadURL() string {
	return fmt.Sprintf(`https://github.com/coreruleset/coreruleset/releases/download/v%s/coreruleset-%s.tar.gz`, crsRelease, crsRelease)
}

// CrsStatus 检测 CRS 是否已安装及版本。
func (s *Service) CrsStatus() (installed bool, version string) {
	setup := filepath.Join(crsDir(), `crs-setup.conf`)
	if _, err := os.Stat(setup); err != nil {
		return false, ``
	}
	if data, err := os.ReadFile(filepath.Join(crsDir(), `version`)); err == nil {
		version = strings.TrimSpace(string(data))
	}
	if strings.Compare(version, ``) == 0 {
		version = crsRelease
	}
	return true, version
}

// InstallCrs 下载并安装 OWASP CRS（幂等：已存在同版本则跳过）。
// 返回安装说明 / 跳过说明。
func (s *Service) InstallCrs() (string, error) {
	installed, version := s.CrsStatus()
	if installed && strings.Compare(version, crsRelease) == 0 {
		return fmt.Sprintf(`OWASP CRS %s 已安装，无需重复下载`, version), nil
	}
	if err := ensureDirs(); err != nil {
		return ``, err
	}
	tmpDir := filepath.Join(dataDir(), `.crs-download`)
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return ``, err
	}
	// 下载发布包（curl -fsSL，失败回退 wget）
	archive := filepath.Join(tmpDir, `crs.tar.gz`)
	download := gcsexec.Run(120, `curl`, `-fsSL`, `-o`, archive, crsDownloadURL())
	if download.Err != nil {
		download = gcsexec.Run(120, `wget`, `-q`, `-O`, archive, crsDownloadURL())
		if download.Err != nil {
			return ``, fmt.Errorf(`下载 CRS 失败：%s %s`, strings.TrimSpace(download.Output), download.Err)
		}
	}
	// 解压到临时目录：先逐个条目校验（绝对路径 / .. / 链接逃逸一律拒绝），再解压
	extract := filepath.Join(tmpDir, `extract`)
	if err := os.MkdirAll(extract, 0o750); err != nil {
		return ``, err
	}
	if err := crsArchiveSafe(archive, extract); err != nil {
		return ``, err
	}
	if res := gcsexec.Run(60, `tar`, `-xzf`, archive, `-C`, extract); res.Err != nil {
		return ``, fmt.Errorf(`CRS 解压失败：%s`, strings.TrimSpace(res.Output))
	}
	// 定位解压根（coreruleset-<ver>/）并原子替换 data/waf/crs
	entries, err := os.ReadDir(extract)
	if err != nil || len(entries) == 0 {
		return ``, fmt.Errorf(`CRS 解压目录为空`)
	}
	src := filepath.Join(extract, entries[0].Name())
	if !isDir(src) {
		src = extract
	}
	if err := replaceDir(crsDir(), src); err != nil {
		return ``, err
	}
	// crs-setup.conf.example → crs-setup.conf（CRS v4 要求复制启用）
	setupExample := filepath.Join(crsDir(), `crs-setup.conf.example`)
	setup := filepath.Join(crsDir(), `crs-setup.conf`)
	if _, err := os.Stat(setup); err != nil {
		if data, rerr := os.ReadFile(setupExample); rerr == nil { // #nosec G304,G306,G703 -- 路径为 crsDir() 下固定文件名，CRS 规则需被 nginx worker 读取
			_ = os.WriteFile(setup, data, 0o640) // #nosec G306,G703 -- CRS 规则文件需被 nginx worker 读取，路径为 crsDir() 下固定文件名
		}
	}
	_ = os.WriteFile(filepath.Join(crsDir(), `version`), []byte(crsRelease+"\n"), 0o640) // #nosec G306 -- CRS 版本标记文件，需被 nginx worker 读取，0640 为最小可用权限
	_ = os.RemoveAll(tmpDir)
	return fmt.Sprintf(`OWASP CRS %s 安装完成（%s）`, crsRelease, crsDir()), nil
}

// crsArchiveSafe 解压前逐条校验 CRS 归档：条目名必须落在 extract 之内，
// 符号链接 / 硬链接只接受指向目录内部的相对目标。
//
// 下载源是 GitHub release，属于外部输入；只判 `tar -tzf` 的退出码等于没校验
// （输出里一个条目都没看过），必须自己解析条目名。
func crsArchiveSafe(archive, extract string) error {
	f, err := os.Open(archive) // #nosec G304 -- 下载到本服务临时目录的归档
	if err != nil {
		return fmt.Errorf(`CRS 归档打开失败：%w`, err)
	}
	defer func() { _ = f.Close() }() // #nosec G307 -- 只读文件，关闭失败不影响校验结果
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf(`CRS 归档不是 gzip 格式：%w`, err)
	}
	defer func() { _ = gz.Close() }() // #nosec G307 -- 同上
	tr := tar.NewReader(gz)
	for {
		hdr, next := tr.Next()
		if next == io.EOF {
			return nil
		}
		if next != nil {
			return fmt.Errorf(`CRS 归档读取失败：%w`, next)
		}
		target, perr := pathguard.EntryPath(extract, hdr.Name)
		if perr != nil {
			return fmt.Errorf(`CRS 归档不安全：%w`, perr)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			if perr = pathguard.LinkWithin(extract, target, hdr.Linkname); perr != nil {
				return fmt.Errorf(`CRS 归档不安全：%w`, perr)
			}
		}
	}
}

// replaceDir 原子替换目录：旧目录改名备份，新目录移入。
func replaceDir(dst, src string) error {
	backup := dst + `.old`
	_ = os.RemoveAll(backup)
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(src, dst); err != nil {
		_ = os.Rename(backup, dst) // 回滚
		return err
	}
	return os.RemoveAll(backup)
}

// isDir 是否为目录。
func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi != nil && fi.IsDir()
}
