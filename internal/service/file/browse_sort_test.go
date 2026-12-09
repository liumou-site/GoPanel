package file

import (
	"strings"
	"testing"
	"time"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// TestSortEntriesDescending 降序排序的正确性：
//   - 目录恒在前，不随方向翻转；
//   - 降序是升序的逆序（此前用 `!less` 实现，相等项也返回 true，破坏严格弱序）；
//   - 未知 / 空排序字段等价于按名称排序。
func TestSortEntriesDescending(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entries := []filedata.Entry{
		{Name: `a.txt`, Kind: filedata.KindFile, Size: 10, ModTime: base},
		{Name: `b.txt`, Kind: filedata.KindFile, Size: 30, ModTime: base.Add(2 * time.Hour)},
		{Name: `c.txt`, Kind: filedata.KindFile, Size: 20, ModTime: base.Add(time.Hour)},
		{Name: `dir`, Kind: filedata.KindDir},
	}

	names := func(list []filedata.Entry) []string {
		out := make([]string, 0, len(list))
		for _, e := range list {
			out = append(out, e.Name)
		}
		return out
	}

	cases := []struct {
		sortBy string
		desc   bool
		want   []string
	}{
		{`name`, false, []string{`dir`, `a.txt`, `b.txt`, `c.txt`}},
		{`name`, true, []string{`dir`, `c.txt`, `b.txt`, `a.txt`}},
		{`size`, false, []string{`dir`, `a.txt`, `c.txt`, `b.txt`}},
		{`size`, true, []string{`dir`, `b.txt`, `c.txt`, `a.txt`}},
		{`mod_time`, true, []string{`dir`, `b.txt`, `c.txt`, `a.txt`}},
		{``, false, []string{`dir`, `a.txt`, `b.txt`, `c.txt`}},
		{`unknown`, true, []string{`dir`, `c.txt`, `b.txt`, `a.txt`}},
	}
	for _, c := range cases {
		list := make([]filedata.Entry, len(entries))
		copy(list, entries)
		sortEntries(list, c.sortBy, c.desc)
		got := names(list)
		for i := range c.want {
			if strings.Compare(got[i], c.want[i]) != 0 {
				t.Fatalf(`sortBy=%q desc=%v 期望 %v，实际 %v`, c.sortBy, c.desc, c.want, got)
			}
		}
	}
}
