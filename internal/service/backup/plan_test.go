// plan_test.go 计划表达式、ID 解析与目标展开辅助的纯函数测试。
package backup

import (
	"strings"
	"testing"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// TestNextRunAt cron 解析与下次执行时间。
func TestNextRunAt(t *testing.T) {
	next, err := nextRunAt(`0 2 * * *`)
	if err != nil {
		t.Fatalf("合法表达式不应报错: %v", err)
	}
	if next <= uint(time.Now().Unix()) {
		t.Errorf("下次执行时间应在未来: %d", next)
	}
	if _, err = nextRunAt(`bad spec`); err == nil {
		t.Error(`非法表达式应报错`)
	}
	if _, err = nextRunAt(`0 2 * * * *`); err == nil {
		t.Error(`6 段表达式应报错（仅支持 5 段）`)
	}
}

// TestParseIdList 计划 ID 集合解析。
func TestParseIdList(t *testing.T) {
	cases := []struct {
		raw  string
		want []uint
	}{
		{``, nil},
		{`all`, nil},
		{`1,2,3`, []uint{1, 2, 3}},
		{` 1 , 2 `, []uint{1, 2}},
		{`1,x,0`, []uint{1}},
	}
	for _, c := range cases {
		got := backupdata.ParseIdList(c.raw)
		if len(got) != len(c.want) {
			t.Errorf("ParseIdList(%q) 长度不符: %v", c.raw, got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("ParseIdList(%q) 内容不符: %v", c.raw, got)
			}
		}
	}
}

// TestNormalizeIdCsv ID 串清洗。
func TestNormalizeIdCsv(t *testing.T) {
	if got := normalizeIdCsv(` 1 , ,2 `); strings.Compare(got, `1,2`) != 0 {
		t.Errorf("normalizeIdCsv 结果不符: %q", got)
	}
}

// TestTargetTypeText 类型文案。
func TestTargetTypeText(t *testing.T) {
	if strings.Compare(targetTypeText(backupdata.TargetApp), `应用`) != 0 || strings.Compare(targetTypeText(`x`), `x`) != 0 {
		t.Error(`目标类型文案不符`)
	}
}

// TestDbDumpFileName 包内 dump 文件名与类型对应。
func TestDbDumpFileName(t *testing.T) {
	if strings.Compare(dbDumpFileName(`mysql`), `dump.sql.gz`) != 0 || strings.Compare(dbDumpFileName(`redis`), `dump.rdb`) != 0 ||
		strings.Compare(dbDumpFileName(`mongodb`), `dump.gz`) != 0 {
		t.Error(`dump 文件名映射不符`)
	}
}
