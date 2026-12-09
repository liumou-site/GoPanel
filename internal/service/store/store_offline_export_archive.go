// store_offline_export_archive.go 导出的主应用包打包。
//   - docker：核对镜像在本机齐备后 docker save 打包（输出流式 gzip 压缩落盘，
//     归档可能数 GB，不走 gcsexec.Run——其输出进内存）；
//   - binary：离线导入的应用直接复用原始安装包（永久文件，不删）；在线安装的
//     应用把工作目录重打包为 .tar.gz（保留相对路径与文件权限，排除 .env /
//     .env.example——含密钥的变量文件由目标机安装时重新生成）。
package service

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// StoreExportArchive 导出的主应用包文件：Path 为归档绝对路径，Remove 表示
// 下载完成后是否可删除（临时生成的归档可删；离线导入应用复用的原包必须保留，
// 删了会让该应用的重新安装 / 升级找不到安装包）。
type StoreExportArchive struct {
	Path   string // 归档文件绝对路径
	Remove bool   // 下载完成后是否删除
}

// InstalledExportArchive 打包导出的主应用包，返回归档文件路径与清理标记。
// docker 应用为 docker save 的镜像归档（临时文件，可删）；binary 应用为
// 工作目录重打包（临时文件，可删）或离线导入应用复用的原始安装包（保留）。
func (s *StoreService) InstalledExportArchive(id uint) (*StoreExportArchive, error) {
	src, err := s.loadExportSource(id)
	if err != nil {
		return nil, err
	}
	switch src.typ {
	case StoreTypeDocker:
		path, err := s.exportDockerArchive(src)
		if err != nil {
			return nil, err
		}
		return &StoreExportArchive{Path: path, Remove: true}, nil
	case StoreTypeBinary:
		return s.exportBinaryArchive(src)
	case StoreTypePackage:
		return s.exportPackageArchive(src)
	default:
		return nil, fmt.Errorf(`不支持的部署类型 %q，无法导出主应用包`, src.typ)
	}
}

// exportDockerArchive docker 主应用包：核对镜像在本机齐备后 docker save 打包，
// 输出流式 gzip 压缩落盘（.tar.gz）。镜像不齐时点名缺失镜像，提示重新拉取。
func (s *StoreService) exportDockerArchive(src *storeExportSource) (string, error) {
	composePath := filepath.Join(src.workDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, fmt.Errorf(`%w: 工作目录缺少 compose.yaml，无法打包镜像`, berrors.ErrInvalidInput)
	}
	images, err := storeComposeImages(src.workDir)
	if err != nil {
		return ``, fmt.Errorf(`%w: 读取编排镜像清单失败: %v`, berrors.ErrInvalidInput, err)
	}
	if len(images) == 0 {
		return ``, fmt.Errorf(`%w: 编排未引用任何镜像，没有可打包的内容`, berrors.ErrInvalidInput)
	}
	for _, image := range images {
		if res := gcsexec.Run(storeOfflineImageInspectTimeout, `docker`, storeDockerArgs(`image`, `inspect`, image)...); res.Err != nil {
			return ``, fmt.Errorf(`%w: 镜像 %s 不在本机（被清理或未拉取成功），请先拉取镜像后重新导出`,
				berrors.ErrInvalidInput, image)
		}
	}
	dockerBin := gcsexec.LookPath(`docker`)
	if strings.Compare(dockerBin, ``) == 0 {
		return ``, fmt.Errorf(`宿主环境缺少 docker 命令，无法打包镜像`)
	}
	target, err := s.storeExportTempPath()
	if err != nil {
		return ``, err
	}
	if err := storeExportDockerSave(dockerBin, images, target); err != nil {
		_ = os.Remove(target)
		return ``, err
	}
	logger.Info(`导出离线镜像归档完成`,
		zap.String(`ident`, src.spec.Ident), zap.Strings(`images`, images), zap.String(`file`, target))
	return target, nil
}

// storeExportDockerSave 执行 docker save 并把输出流式 gzip 压缩写入 target。
// 镜像归档可能数 GB，不能走 gcsexec.Run（输出进内存），这里直接驱动
// os/exec：超时与退出码校验齐备，失败即删除半成品归档（stderr 进错误信息）。
func storeExportDockerSave(dockerBin string, images []string, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), storeExportDockerSaveTimeout*time.Second)
	defer cancel()
	// #nosec G204 -- dockerBin 来自 PATH 查找，镜像引用来自 compose config 解析
	cmd := exec.CommandContext(ctx, dockerBin, append([]string{`save`}, images...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := os.Create(target) // #nosec G304 -- target 由 storeExportTempPath 生成，非用户输入
	if err != nil {
		return fmt.Errorf(`创建导出归档失败: %v`, err)
	}
	gz := gzip.NewWriter(out)
	cmd.Stdout = gz
	runErr := cmd.Run()
	// 先关 gzip（收尾写 gzip 尾块）再关文件；两处错误都要在 runErr 之上呈报
	gzErr := gz.Close()
	outErr := out.Close()
	if runErr != nil {
		_ = os.Remove(target)
		if ctx.Err() != nil {
			return fmt.Errorf(`docker save 执行超时（%d 秒），可稍后重试或手工导出后上传`, storeExportDockerSaveTimeout)
		}
		detail := strings.TrimSpace(stderr.String())
		if strings.Compare(detail, ``) == 0 {
			detail = runErr.Error()
		}
		return fmt.Errorf(`打包镜像失败：%s（镜像可能已被清理，请重新拉取后导出）`, detail)
	}
	if gzErr != nil {
		_ = os.Remove(target)
		return fmt.Errorf(`压缩导出归档失败: %v`, gzErr)
	}
	if outErr != nil {
		_ = os.Remove(target)
		return fmt.Errorf(`写入导出归档失败: %v`, outErr)
	}
	return nil
}

// exportPackageArchive 原生包主应用包：离线导入的应用复用上传的原包（永久文件），
// 在线安装的应用直接导出工作目录中保存的 .deb / .rpm（临时副本，可删）。
func (s *StoreService) exportPackageArchive(src *storeExportSource) (*StoreExportArchive, error) {
	meta := storePackageReadMeta(src.workDir)
	if strings.Compare(src.app.RepoKey, StoreOfflineRepoKey) == 0 {
		if archive, err := s.storeOfflinePackageArchive(src.spec.Ident, meta.Format); err == nil {
			return &StoreExportArchive{Path: archive, Remove: false}, nil
		}
	}
	source := filepath.Join(src.workDir, storePackageFile(meta.Format))
	if info, err := os.Stat(source); err != nil || info.IsDir() {
		return nil, fmt.Errorf(`%w: 工作目录中未找到安装包 %s，无法导出`, berrors.ErrInvalidInput, storePackageFile(meta.Format))
	}
	target, err := s.storeExportTempPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(source) // #nosec G304 -- 路径由工作目录与固定文件名拼接
	if err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	// #nosec G703 -- target 由 storeExportTempPath 在离线暂存目录生成，非外部输入
	if err := os.WriteFile(target, data, 0o644); err != nil { // #nosec G306 -- 导出的是官方安装包，不含密钥，按归档惯例 0644
		_ = os.Remove(target)
		return nil, err
	}
	logger.Info(`导出原生包应用归档完成`, zap.String(`ident`, src.spec.Ident), zap.String(`file`, target))
	return &StoreExportArchive{Path: target, Remove: true}, nil
}

// exportBinaryArchive binary 主应用包：离线导入的应用直接复用原始安装包
// （永久文件，Remove=false）；在线安装的应用把工作目录重打包为 .tar.gz
// （保留相对路径与文件权限，排除 .env / .env.example——含密钥的变量文件
// 由目标机安装时重新生成）。
func (s *StoreService) exportBinaryArchive(src *storeExportSource) (*StoreExportArchive, error) {
	if src.spec.Binary == nil {
		return nil, fmt.Errorf(`%w: 应用描述缺少 [binary] 段，无法导出主应用包`, berrors.ErrInvalidInput)
	}
	if strings.Compare(src.app.RepoKey, StoreOfflineRepoKey) == 0 {
		if archive, err := s.storeOfflineBinaryArchive(src.spec.Ident); err == nil {
			return &StoreExportArchive{Path: archive, Remove: false}, nil
		}
	}
	binaryPath := storeBinaryResolveArch(src.spec.Binary.BinaryPath)
	abs := filepath.Join(src.workDir, filepath.FromSlash(binaryPath))
	if info, err := os.Stat(abs); err != nil || info.IsDir() {
		return nil, fmt.Errorf(`%w: 工作目录中未找到声明的可执行文件 %s，无法打包主应用包`, berrors.ErrInvalidInput, binaryPath)
	}
	target, err := s.storeExportTempPath()
	if err != nil {
		return nil, err
	}
	if err := storeExportTarWorkDir(src.workDir, target); err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	logger.Info(`导出离线应用归档完成`, zap.String(`ident`, src.spec.Ident), zap.String(`file`, target))
	return &StoreExportArchive{Path: target, Remove: true}, nil
}

// storeExportTarWorkDir 把应用工作目录打包为 gzip 压缩的 tar 归档。
// 条目为相对工作目录的路径（离线安装解压根即工作目录，binary_path 按相对
// 路径定位）；排除变量文件（.env / .env.example），文件权限原样保留。
func storeExportTarWorkDir(workDir, target string) error {
	out, err := os.Create(target) // #nosec G304 -- target 由 storeExportTempPath 生成，非用户输入
	if err != nil {
		return fmt.Errorf(`创建导出归档失败: %v`, err)
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	// 用 os.Root 限定根目录：回调里按相对路径打开，符号链接无法逃出 workDir，
	// 同时避免 WalkDir 回调中「先检查后打开」的 TOCTOU（gosec G122）。
	root, rootErr := os.OpenRoot(workDir)
	if rootErr != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = out.Close()
		return fmt.Errorf(`打开导出根目录失败: %v`, rootErr)
	}
	defer func() { _ = root.Close() }()
	writeErr := filepath.WalkDir(workDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(workDir, path)
		if relErr != nil {
			return relErr
		}
		if strings.Compare(rel, `.`) == 0 {
			return nil
		}
		name := filepath.ToSlash(rel)
		if storeExportSkipEntry(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		hdr, hdrErr := tar.FileInfoHeader(info, ``)
		if hdrErr != nil {
			return hdrErr
		}
		hdr.Name = name
		// 归属与时间戳按导出语境脱敏：统一 root，时间清零（可复现打包）
		hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, ``, ``
		hdr.ModTime = time.Time{}
		hdr.AccessTime, hdr.ChangeTime = time.Time{}, time.Time{}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, openErr := root.Open(rel)
		if openErr != nil {
			return openErr
		}
		_, copyErr := io.Copy(tw, f)
		_ = f.Close()
		return copyErr
	})
	twErr := tw.Close()
	gzErr := gz.Close()
	outErr := out.Close()
	switch {
	case writeErr != nil:
		return fmt.Errorf(`打包应用目录失败: %v`, writeErr)
	case twErr != nil:
		return fmt.Errorf(`收尾导出归档失败: %v`, twErr)
	case gzErr != nil:
		return fmt.Errorf(`压缩导出归档失败: %v`, gzErr)
	case outErr != nil:
		return fmt.Errorf(`写入导出归档失败: %v`, outErr)
	}
	return nil
}

// storeExportSkipEntry 导出打包的排除项：变量文件（含密钥，目标机安装时
// 重新生成）与其所在目录。
func storeExportSkipEntry(name string) bool {
	switch name {
	case envfile.FileName, envfile.ExampleFileName:
		return true
	}
	return false
}
