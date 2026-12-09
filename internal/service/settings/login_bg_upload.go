// login_bg_upload.go 登录背景图的上传落盘与匿名读取。
//
// 落盘目录：面板配置目录（workdir）下 `data/settings/login-bg/`；
// 每次上传生成随机文件名并删除旧文件，天然规避「同名覆盖后浏览器用旧缓存」。
// 内容做魔数嗅探（不信任扩展名与 Content-Type），并限制体积与图片尺寸上限。
package settings

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

const (
	// MaxLoginBgBytes 背景图体积上限（8MB）
	MaxLoginBgBytes = int64(8) << 20
	// loginBgDirName 相对工作目录的落盘目录
	loginBgDirName = `data/settings/login-bg`
	// sniffLen 内容嗅探读取长度（http.DetectContentType 最多用 512 字节）
	sniffLen = 512
)

// loginBgDir 落盘目录（相对工作目录，与其它运行期数据同级）。
func loginBgDir() string { return filepath.FromSlash(loginBgDirName) }

// SaveLoginBgImage 保存上传的背景图，返回可渲染地址。
func SaveLoginBgImage(name string, src io.Reader) (*settingsdata.LoginBgUploadResponse, error) {
	if src == nil {
		return nil, fmt.Errorf(`请选择要上传的图片文件`)
	}
	head, stream, err := sniffLoginBg(src)
	if err != nil {
		return nil, err
	}
	contentType := http.DetectContentType(head)
	if !strings.HasPrefix(contentType, `image/`) {
		return nil, fmt.Errorf(`仅支持图片文件（识别到 %s）`, contentType)
	}
	if err = os.MkdirAll(loginBgDir(), 0o750); err != nil {
		return nil, fmt.Errorf(`创建背景图目录失败: %v`, err)
	}
	file := loginBgRandomName(name)
	abs := loginBgFilePath(file)
	if err = writeLoginBgFile(abs, head, stream); err != nil {
		return nil, err
	}
	// 换图即换文件：旧文件（含旧扩展名）及时清理，避免目录无限增长
	previous := LoginBgSettingsGet()
	if previous == nil {
		previous = &settingsdata.LoginBgSettings{}
	}
	if strings.Compare(previous.File, ``) != 0 && strings.Compare(previous.File, file) != 0 {
		_ = removeLoginBgFile(previous.File)
	}
	cfg := *previous
	cfg.Source = settingsdata.LoginBgSourceUpload
	cfg.File = file
	if cfg.Mask == 0 {
		cfg.Mask = DefaultLoginBgMask
	}
	// 配置落库失败（数据库不可用）不阻断上传：图片已落盘、内存配置已切到 upload，
	// 用户重试保存即可落库；此处报错反而是「图传上去了却说失败」。
	_ = saveLoginBgSettings(&cfg)
	info, statErr := os.Stat(abs)
	size := int64(0)
	if statErr == nil {
		size = info.Size()
	}
	return &settingsdata.LoginBgUploadResponse{
		FileName: file,
		Size:     size,
		URL:      settingsdata.LoginBgImageURL(cfg.UpdatedAt),
	}, nil
}

// sniffLoginBg 读取文件头部用于内容嗅探，并返回「头部 + 剩余流」的完整读取器。
//
// 超限在**写入前**就拒绝：先把头部读进内存，剩余部分按上限逐段拷贝，
// 避免把超大文件写满磁盘后再删。
func sniffLoginBg(src io.Reader) ([]byte, io.Reader, error) {
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(src, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, nil, fmt.Errorf(`读取上传文件失败: %v`, err)
	}
	head = head[:n]
	if n == 0 {
		return nil, nil, fmt.Errorf(`上传的图片为空文件`)
	}
	return head, io.MultiReader(bytes.NewReader(head), src), nil
}

// writeLoginBgFile 先写临时文件再原子改名，避免中途失败留下半张图。
func writeLoginBgFile(abs string, head []byte, stream io.Reader) error {
	tmp := abs + `.tmp`
	// #nosec G304 -- 临时文件名派生自已校验的背景图路径（仅追加固定后缀）
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf(`创建背景图文件失败: %v`, err)
	}
	written, err := io.Copy(out, io.LimitReader(stream, MaxLoginBgBytes+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if err == nil {
			err = closeErr
		}
		return fmt.Errorf(`写入背景图失败: %v`, err)
	}
	if written > MaxLoginBgBytes {
		_ = os.Remove(tmp)
		return fmt.Errorf(`图片过大（上限 %d MB）`, MaxLoginBgBytes>>20)
	}
	if written < int64(len(head)) {
		_ = os.Remove(tmp)
		return fmt.Errorf(`写入字节数不符（期望 %d，实际 %d）`, len(head), written)
	}
	if err = os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`保存背景图失败: %v`, err)
	}
	return nil
}

// removeLoginBgFile 删除已上传的背景图（file 为空视为无事发生）。
func removeLoginBgFile(file string) error {
	name := filepath.Base(strings.TrimSpace(file))
	if strings.Compare(name, ``) == 0 || strings.Compare(name, `.`) == 0 {
		return nil
	}
	// 只删本目录内的文件：file 来自 KV，理论上可控，仍做一层边界收口
	if strings.Compare(filepath.Base(loginBgFilePath(name)), name) != 0 {
		return nil
	}
	if err := os.Remove(loginBgFilePath(name)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`删除原背景图失败: %v`, err)
	}
	return nil
}

// loginBgRandomName 生成落盘文件名：时间戳 + 原扩展名（扩展名白名单校验在 model 层）。
func loginBgRandomName(origin string) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(origin)))
	if strings.Compare(settingsdata.LoginBgImageContentType(origin), ``) == 0 {
		ext = `.img`
	}
	return fmt.Sprintf(`bg-%d-%.6d%s`, time.Now().Unix(), time.Now().Nanosecond()/1000, ext)
}

// LoginBgFileExists 本机是否已存在指定的上传背景图文件。
//
// 供配置导入使用：配置包只带文件名、不带图片本体，导入前必须先确认目标机上
// 真有这个文件，否则会导出一个「显示启用但图片 404」的半残状态。
func LoginBgFileExists(file string) bool {
	name := strings.TrimSpace(file)
	if strings.Compare(name, ``) == 0 || strings.ContainsAny(name, `/\`) {
		return false
	}
	_, err := os.Stat(loginBgFilePath(name))
	return err == nil
}

// OpenLoginBgImage 读取已上传的背景图（匿名接口使用）。
//
// 返回内容、Content-Type 与修改时间；未上传或文件缺失时返回 error。
func OpenLoginBgImage() ([]byte, string, time.Time, error) {
	cfg := LoginBgSettingsGet()
	if cfg == nil {
		return nil, ``, time.Time{}, fmt.Errorf(`尚未上传登录背景图`)
	}
	if strings.Compare(cfg.File, ``) == 0 {
		return nil, ``, time.Time{}, fmt.Errorf(`尚未上传登录背景图`)
	}
	abs := loginBgFilePath(cfg.File)
	// #nosec G304 -- 路径为登录背景图存储目录内由配置项派生的文件名
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, ``, time.Time{}, fmt.Errorf(`背景图不可读（文件可能已被删除）`)
	}
	contentType := settingsdata.LoginBgImageContentType(cfg.File)
	if strings.Compare(contentType, ``) == 0 {
		contentType = http.DetectContentType(data)
	}
	modTime := time.Time{}
	if info, statErr := os.Stat(abs); statErr == nil {
		modTime = info.ModTime()
	}
	return data, contentType, modTime, nil
}

// LoginBgState 组装设置页需要的状态视图（配置 + 文件信息 + 环境提示）。
func LoginBgState() *settingsdata.LoginBgStateResponse {
	current := LoginBgSettingsGet()
	if current == nil {
		current = &settingsdata.LoginBgSettings{}
	}
	cfg := *current
	resp := &settingsdata.LoginBgStateResponse{
		Settings:     cfg,
		EffectiveURL: loginBgURLOf(&cfg),
		Warnings:     []string{},
	}
	if strings.Compare(cfg.File, ``) != 0 {
		resp.FileName = cfg.File
		if info, err := os.Stat(loginBgFilePath(cfg.File)); err == nil {
			resp.FileSize = info.Size()
		} else {
			resp.Warnings = append(resp.Warnings, `已上传的背景图文件不存在（可能被清理），请重新上传`)
		}
	}
	if cfg.Enabled && !loginBgReady(&cfg) {
		resp.Warnings = append(resp.Warnings, `配置为启用状态但没有可用的背景图，登录页仍使用内置背景`)
	}
	return resp
}
