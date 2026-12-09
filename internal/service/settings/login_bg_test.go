package settings

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// withTempLoginBgDir 把落盘目录切到临时目录并清空缓存，保证用例互不影响。
//
// 之所以能这么切：loginBgDir 只依赖工作目录，测试用 os.Chdir 隔离；
// KV 侧在数据库未就绪时一律回退默认值（与本机 `go test` 环境一致），
// 因此这里验证的是「图片落盘 + 校验 + 状态组装」这条不依赖数据库的路径。
func withTempLoginBgDir(t *testing.T) {
	t.Helper()
	resetLoginBgCache()
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	if err = os.Chdir(dir); err != nil {
		t.Fatalf("切换工作目录失败: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(old)
		resetLoginBgCache()
	})
}

// pngBytes 生成一张真实的 2x2 PNG（http.DetectContentType 能识别为 image/png）。
func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func TestLoginBgImageContentType(t *testing.T) {
	cases := map[string]string{
		`a.PNG`: `image/png`, `b.jpeg`: `image/jpeg`, `c.webp`: `image/webp`,
		`d.svg`: `image/svg+xml`, `e.txt`: ``, `f`: ``,
	}
	for name, want := range cases {
		if got := settingsdata.LoginBgImageContentType(name); strings.Compare(got, want) != 0 {
			t.Errorf("LoginBgImageContentType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestValidateLoginBgURL(t *testing.T) {
	ok := []string{
		`https://cdn.example.com/a.png`,
		`http://10.0.0.1:8080/bg.jpg?v=2`,
		`/logo.png`,
	}
	for _, raw := range ok {
		if _, err := settingsdata.ValidateLoginBgURL(raw); err != nil {
			t.Errorf("%q 应通过校验，却报错 %v", raw, err)
		}
	}
	// javascript: / data: 会被写进 CSS url()，必须挡住；协议相对地址与相对路径同理
	bad := []string{
		``, `javascript:alert(1)`, `data:image/png;base64,AAA`,
		`//evil.com/a.png`, `ftp://x/a.png`, `https://`, `a.png`,
	}
	for _, raw := range bad {
		if _, err := settingsdata.ValidateLoginBgURL(raw); err == nil {
			t.Errorf("%q 应被拒绝", raw)
		}
	}
}

func TestLoginBgNormalize(t *testing.T) {
	if got := settingsdata.NormalizeLoginBgMask(-5); got != 0 {
		t.Errorf("负数应收敛为 0，得到 %d", got)
	}
	if got := settingsdata.NormalizeLoginBgMask(130); got != 100 {
		t.Errorf("超上限应收敛为 100，得到 %d", got)
	}
	if got := settingsdata.NormalizeLoginBgSource(`UPLOAD`); strings.Compare(got, settingsdata.LoginBgSourceUpload) != 0 {
		t.Errorf("UPLOAD 应归一化为 upload，得到 %q", got)
	}
	if got := settingsdata.NormalizeLoginBgSource(`whatever`); strings.Compare(got, settingsdata.LoginBgSourceURL) != 0 {
		t.Errorf("非法来源应回退 url，得到 %q", got)
	}
}

func TestSaveLoginBgImageRejectsNonImage(t *testing.T) {
	withTempLoginBgDir(t)
	if _, err := SaveLoginBgImage(`x.png`, strings.NewReader(`not an image`)); err == nil {
		t.Fatal("非图片内容应被拒绝")
	}
	if _, err := SaveLoginBgImage(`x.png`, strings.NewReader(``)); err == nil {
		t.Fatal("空文件应被拒绝")
	}
}

func TestSaveLoginBgImageWritesFileAndState(t *testing.T) {
	withTempLoginBgDir(t)
	body := pngBytes(t)
	res, err := SaveLoginBgImage(`wall.png`, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("上传应成功，却报错 %v", err)
	}
	if res.Size != int64(len(body)) {
		t.Errorf("返回体积 = %d，期望 %d", res.Size, len(body))
	}
	if !strings.HasSuffix(res.FileName, `.png`) {
		t.Errorf("落盘文件名应保留 png 扩展名，得到 %q", res.FileName)
	}
	if _, err = os.Stat(filepath.Join(`data`, `settings`, `login-bg`, res.FileName)); err != nil {
		t.Fatalf("落盘文件不存在: %v", err)
	}
	// 上传即把来源切到 upload；数据库不可用时配置读回默认值，
	// 因此这里直接校验文件与读取接口，不依赖 KV 往返。
	data, contentType, _, err := OpenLoginBgImage()
	if err != nil {
		t.Fatalf("读取已上传图片失败: %v", err)
	}
	if strings.Compare(contentType, `image/png`) != 0 {
		t.Errorf("Content-Type = %q，期望 image/png", contentType)
	}
	if !bytes.Equal(data, body) {
		t.Error("读回内容与上传内容不一致")
	}
}

func TestSaveLoginBgImageReplacesOldFile(t *testing.T) {
	withTempLoginBgDir(t)
	first, err := SaveLoginBgImage(`a.png`, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("首次上传失败: %v", err)
	}
	// 模拟「已有一张图」的配置：换图后旧文件应被清理
	cfg := defaultLoginBgSettings()
	cfg.Source = settingsdata.LoginBgSourceUpload
	cfg.File = first.FileName
	setLoginBgCache(cfg)
	second, err := SaveLoginBgImage(`b.png`, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("二次上传失败: %v", err)
	}
	if strings.Compare(second.FileName, first.FileName) == 0 {
		t.Fatal("换图应生成新文件名（避免浏览器复用旧缓存）")
	}
	if _, err = os.Stat(loginBgFilePath(first.FileName)); !os.IsNotExist(err) {
		t.Errorf("旧文件应被删除，stat 返回 %v", err)
	}
}

func TestLoginBgStateWarnsWhenFileMissing(t *testing.T) {
	withTempLoginBgDir(t)
	cfg := defaultLoginBgSettings()
	cfg.Enabled = true
	cfg.Source = settingsdata.LoginBgSourceUpload
	cfg.File = `bg-gone.png`
	setLoginBgCache(cfg)
	state := LoginBgState()
	if len(state.Warnings) == 0 {
		t.Fatal("文件缺失时应给出提示")
	}
	if strings.Compare(state.EffectiveURL, ``) == 0 {
		t.Error("upload 来源应返回固定接口地址")
	}
}

func TestLoginBgEffectiveURLBySource(t *testing.T) {
	withTempLoginBgDir(t)
	cfg := defaultLoginBgSettings()
	setLoginBgCache(cfg)
	if got := LoginBgEffectiveURL(); strings.Compare(got, ``) != 0 {
		t.Errorf("未启用时应为空，得到 %q", got)
	}
	cfg.Enabled = true
	cfg.Source = settingsdata.LoginBgSourceURL
	cfg.URL = `https://cdn.example.com/a.png`
	setLoginBgCache(cfg)
	if got := LoginBgEffectiveURL(); strings.Compare(got, cfg.URL) != 0 {
		t.Errorf("外链来源应回原地址，得到 %q", got)
	}
}
