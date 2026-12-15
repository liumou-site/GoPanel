package upgrade

import (
	"testing"
	"time"
)

func TestInWindow(t *testing.T) {
	base := time.Date(2026, 12, 15, 0, 0, 0, 0, time.Local)
	at := func(h, m int) time.Time {
		return base.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	cases := []struct {
		name       string
		now        time.Time
		start, end string
		want       bool
	}{
		{`窗口内`, at(3, 0), `00:00`, `06:00`, true},
		{`窗口起点含`, at(0, 0), `00:00`, `06:00`, true},
		{`窗口终点不含`, at(6, 0), `00:00`, `06:00`, false},
		{`窗口外`, at(12, 0), `00:00`, `06:00`, false},
		{`跨午夜上半段`, at(23, 30), `22:00`, `06:00`, true},
		{`跨午夜下半段`, at(5, 59), `22:00`, `06:00`, true},
		{`跨午夜外`, at(12, 0), `22:00`, `06:00`, false},
		{`起点非法`, at(3, 0), `24:00`, `06:00`, false},
		{`终点非法`, at(3, 0), `00:00`, `ab:cd`, false},
		{`起点为空`, at(3, 0), ``, `06:00`, false},
		{`起止相同视为无效窗口`, at(3, 0), `03:00`, `03:00`, false},
	}
	for _, tc := range cases {
		if got := inWindow(tc.now, tc.start, tc.end); got != tc.want {
			t.Errorf(`%s: inWindow = %v, want %v`, tc.name, got, tc.want)
		}
	}
}
