package bastion

import (
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

func TestScreenModeTracking(t *testing.T) {
	s := NewLiveSession("s1", &SessionOpenInput{HostUuid: "h1"})
	if s.FullScreen() {
		t.Fatal("初始不应处于全屏模式")
	}
	s.WriteOutput([]byte("hello\x1b[?1049hworld"))
	if !s.FullScreen() {
		t.Fatal("应识别进入全屏模式")
	}
	s.WriteOutput([]byte("\x1b[?1049l"))
	if s.FullScreen() {
		t.Fatal("应识别退出全屏模式")
	}
}

func TestScreenModeIgnoresOtherFrames(t *testing.T) {
	s := NewLiveSession("s2", &SessionOpenInput{HostUuid: "h1"})
	s.WriteOutput([]byte("plain output without escapes"))
	if s.FullScreen() {
		t.Fatal("普通输出不应切换模式")
	}
}

func TestScreenModeSameFrameEnterExit(t *testing.T) {
	mode, changed := scanScreenMode([]byte("\x1b[?1049h... \x1b[?47l"), false)
	if !changed || mode {
		t.Fatalf("同帧内先入后出应回到非全屏: mode=%v changed=%v", mode, changed)
	}
}

func TestWatermarkRender(t *testing.T) {
	setting, err := WatermarkGet()
	if err != nil {
		t.Fatalf("读取水印设置失败: %v", err)
	}
	if setting == nil {
		t.Fatal("水印设置不应为 nil")
	}
	live := NewLiveSession("s3", &SessionOpenInput{HostUuid: "h1", HostName: "web-1", Account: "root"})
	view := WatermarkForSession(live)
	if view == nil || strings.Compare(view.Text, "") == 0 {
		t.Fatalf("启用时应渲染出水印文本: %#v", view)
	}
}

func TestWatermarkDisabledReturnsNil(t *testing.T) {
	newBastionTestDB(t)
	if _, err := WatermarkSave(&bastiondata.WatermarkRequest{Enabled: false, Text: "x", Opacity: 10, FontSize: 16}); err != nil {
		t.Fatalf("保存水印设置失败: %v", err)
	}
	live := NewLiveSession("s4", &SessionOpenInput{HostUuid: "h1"})
	if view := WatermarkForSession(live); view != nil {
		t.Fatalf("禁用时不应下发水印: %#v", view)
	}
}

func TestWatermarkNormalizeClamps(t *testing.T) {
	w := &bastiondata.WatermarkSetting{Text: "  {user}  ", Opacity: 999, FontSize: -3, Style: "weird"}
	w.Normalize()
	if w.Opacity != bastiondata.WatermarkDefaultOpacity || w.FontSize != bastiondata.WatermarkDefaultSize {
		t.Fatalf("越界参数应回落默认值: %#v", w)
	}
	if strings.Compare(w.Style, bastiondata.WatermarkStyleDiagonal) != 0 {
		t.Fatalf("非法样式应回落 diagonal: %q", w.Style)
	}
	if strings.Compare(w.Text, "{user}") != 0 {
		t.Fatalf("文本应去空白: %q", w.Text)
	}
}
