// upload.go 文件上传：单个 / 分片 / 整目录（zip）上传落盘。
//
// 参考 1Panel 的做法：大文件走分片上传（前端切片 + 服务端按 chunkIndex 追加），
// 小文件直接表单上传；目录上传由前端打包为 zip 后调用解压接口。
package file

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// maxUploadBytes 单次上传（单文件 / 单片）的字节上限（2GB）。
const maxUploadBytes = int64(2) << 30

// UploadParams 上传落盘参数。
type UploadParams struct {
	// Dir 目标目录（相对根目录，空串为根目录）
	Dir string
	// Name 文件名
	Name string
	// Reader 内容流
	Reader io.Reader
	// Size 内容字节数（<=0 表示未知，不做上限校验）
	Size int64
	// Overwrite 目标已存在时是否覆盖
	Overwrite bool
	// Append 是否追加模式（分片上传的后续分片）
	Append bool
	// Ctx 请求上下文（上传扫描用；为空时用 background）
	Ctx context.Context
}

// Upload 保存上传内容到目标目录，返回落盘后的相对路径。
func (s *Service) Upload(p UploadParams) (string, error) {
	if err := validateName(p.Name); err != nil {
		return ``, err
	}
	if p.Size > maxUploadBytes {
		return ``, fmt.Errorf(`文件过大（上限 %d GB）`, maxUploadBytes>>30)
	}
	dirRel := filedata.NormalizePath(p.Dir)
	dirAbs, err := s.Resolve(dirRel)
	if err != nil {
		return ``, err
	}
	if info, err := os.Stat(dirAbs); err != nil || !info.IsDir() {
		return ``, fmt.Errorf(`目标目录不存在: %s`, displayPath(dirRel))
	}
	rel := filedata.JoinPath(dirRel, strings.TrimSpace(p.Name))
	// 目标文件命中面板配置文件（含同名上传覆盖 / 分片追加）时拦截
	abs, err := s.ResolveForWrite(rel)
	if err != nil {
		return ``, err
	}
	// 分片追加无法逐片判定内容完整，仍直接落盘；完整文件（含覆盖写）先落
	// 同目录临时文件，扫描通过后再 rename —— 命中时目标路径上从未出现过脏文件。
	if p.Append || uploadScanner == nil {
		if err := saveStream(abs, p); err != nil {
			return ``, err
		}
		return rel, nil
	}
	if !p.Overwrite {
		if _, statErr := os.Stat(abs); statErr == nil {
			return ``, fmt.Errorf(`%s 已存在（未勾选覆盖）`, filepath.Base(abs))
		}
	}
	tmp, err := saveTempFile(abs, p)
	if err != nil {
		return ``, err
	}
	ctx := p.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err = uploadScanner(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return ``, err
	}
	if err = os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		return ``, fmt.Errorf(`保存文件失败: %v`, err)
	}
	return rel, nil
}

// saveTempFile 把上传内容写入目标目录下的临时文件（同盘 rename，不产生跨设备拷贝）。
func saveTempFile(abs string, p UploadParams) (string, error) {
	dir := filepath.Dir(abs)
	f, err := os.CreateTemp(dir, `.gopanel-upload-*`)
	if err != nil {
		return ``, fmt.Errorf(`创建临时文件失败: %v`, err)
	}
	name := f.Name()
	written, copyErr := io.Copy(f, p.Reader)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(name)
		return ``, fmt.Errorf(`写入文件失败: %v`, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(name)
		return ``, fmt.Errorf(`写入文件失败: %v`, closeErr)
	}
	if p.Size > 0 && written != p.Size {
		_ = os.Remove(name)
		return ``, fmt.Errorf(`写入字节数不符（期望 %d，实际 %d）`, p.Size, written)
	}
	return name, nil
}

// saveStream 按追加 / 覆盖模式写文件（父目录必须处于根目录边界内）。
func saveStream(abs string, p UploadParams) error {
	flags := os.O_CREATE | os.O_WRONLY
	switch {
	case p.Append:
		flags |= os.O_APPEND
	case p.Overwrite:
		flags |= os.O_TRUNC
	default:
		flags |= os.O_EXCL
	}
	// #nosec G304 -- 路径已经过 ResolveForWrite 白名单与写保护校验
	out, err := os.OpenFile(abs, flags, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf(`%s 已存在（未勾选覆盖）`, filepath.Base(abs))
		}
		return fmt.Errorf(`创建文件失败: %v`, err)
	}
	written, err := io.Copy(out, p.Reader)
	if err != nil {
		_ = out.Close()
		return fmt.Errorf(`写入文件失败: %v`, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf(`写入文件失败: %v`, err)
	}
	if p.Size > 0 && written != p.Size {
		return fmt.Errorf(`写入字节数不符（期望 %d，实际 %d）`, p.Size, written)
	}
	return nil
}
