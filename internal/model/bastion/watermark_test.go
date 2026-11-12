package bastion

import (
	"strings"
	"testing"
)

func TestWatermarkSettingNormalize(t *testing.T) {
	t.Run("零值回落默认", func(t *testing.T) {
		w := &WatermarkSetting{}
		w.Normalize()
		if w.Opacity != WatermarkDefaultOpacity || w.FontSize != WatermarkDefaultSize || w.Style != WatermarkStyleDiagonal {
			t.Fatalf("结果 = %+v", w)
		}
	})

	t.Run("边界内原样保留", func(t *testing.T) {
		w := &WatermarkSetting{Text: "  hello  ", Opacity: WatermarkOpacityMin, FontSize: WatermarkFontSizeMax, Style: WatermarkStyleTile}
		w.Normalize()
		if w.Text != "hello" || w.Opacity != WatermarkOpacityMin || w.FontSize != WatermarkFontSizeMax || w.Style != WatermarkStyleTile {
			t.Fatalf("结果 = %+v", w)
		}
	})

	t.Run("越界与非法样式回落", func(t *testing.T) {
		w := &WatermarkSetting{Opacity: WatermarkOpacityMax + 1, FontSize: WatermarkFontSizeMin - 1, Style: "random"}
		w.Normalize()
		if w.Opacity != WatermarkDefaultOpacity || w.FontSize != WatermarkDefaultSize || w.Style != WatermarkStyleDiagonal {
			t.Fatalf("结果 = %+v", w)
		}
	})

	t.Run("超长文本截断到上限", func(t *testing.T) {
		w := &WatermarkSetting{Text: "  " + strings.Repeat("x", WatermarkTextMaxLength+50)}
		w.Normalize()
		if len(w.Text) != WatermarkTextMaxLength {
			t.Fatalf("文本长度 = %d，期望 %d", len(w.Text), WatermarkTextMaxLength)
		}
	})
}

func TestDefaultWatermark(t *testing.T) {
	w := DefaultWatermark()
	if !w.Enabled || w.Text != "{user} · {host} · {time}" ||
		w.Opacity != WatermarkDefaultOpacity || w.FontSize != WatermarkDefaultSize || w.Style != WatermarkStyleDiagonal {
		t.Fatalf("DefaultWatermark() = %+v", w)
	}
	if got := (WatermarkSetting{}).TableName(); got != "bastion_watermark" {
		t.Fatalf("TableName = %q", got)
	}
}

func TestCommandRuleNormalizeAndValidMatch(t *testing.T) {
	r := &CommandRule{Cmd: "  rm -rf  ", Remark: "  danger ", Match: "  ", Action: "allow"}
	r.Normalize()
	if r.Cmd != "rm -rf" || r.Remark != "danger" || r.Match != MatchContains || r.Action != "block" {
		t.Fatalf("CommandRule.Normalize() = %+v", r)
	}

	for _, v := range []string{MatchContains, MatchRegex} {
		if !ValidMatch(v) {
			t.Errorf("ValidMatch(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"", "CONTAINS", " contains"} {
		if ValidMatch(v) {
			t.Errorf("ValidMatch(%q) 应为 false", v)
		}
	}
}

func TestCommandRuleTouch(t *testing.T) {
	r := &CommandRule{}
	r.Touch(100)
	if r.Created != 100 || r.Updated != 100 {
		t.Fatalf("首次 Touch: %+v", r)
	}
	r.Touch(200)
	if r.Created != 100 || r.Updated != 200 {
		t.Fatalf("二次 Touch 应只更新 Updated: %+v", r)
	}
}

func TestCommandRuleTableName(t *testing.T) {
	if got := (CommandRule{}).TableName(); got != "bastion_command_rule" {
		t.Fatalf("TableName = %q", got)
	}
}
