package systemcheck

import (
	"strings"
	"testing"
)

func TestScorePerfectWhenNoProblems(t *testing.T) {
	report := collect(fixedStatfs(withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
	}), "UUID=root / ext4 defaults 0 1\n"), &fsStat{
		BlockSize: 1024, Blocks: 20 * 1024 * 1024, BlocksFree: 10 * 1024 * 1024,
		BlocksAvail: 10 * 1024 * 1024, Files: 1000, FilesFree: 900,
	}), &FirewallStatus{Backend: `firewalld`, Available: true, Enabled: true, Running: true, Supported: true})
	if report.Score == nil || !report.Score.Available {
		t.Fatalf(`正常采集应给出可用分值: %+v`, report.Score)
	}
	if report.Score.Score != 100 || strings.Compare(report.Score.Grade, GradeExcellent) != 0 {
		t.Fatalf(`无问题应满分优秀，实际 %d / %s`, report.Score.Score, report.Score.Grade)
	}
	if report.Score.Deduction != 0 {
		t.Fatalf(`无问题不应有扣分，实际 %d`, report.Score.Deduction)
	}
}

func TestScoreDeductByLevel(t *testing.T) {
	items := []*Item{
		{Category: CategoryFirewall, Level: LevelWarning},
		{Category: CategoryDisk, Level: LevelError},
		{Category: CategoryInode, Level: LevelInfo},
	}
	s := scoreOf(items, false)
	want := LevelPenalty[LevelWarning] + LevelPenalty[LevelError] + LevelPenalty[LevelInfo]
	if s.Score != 100-want || s.Deduction != want {
		t.Fatalf(`扣分应为 %d，实际 score=%d deduction=%d`, want, s.Score, s.Deduction)
	}
	// 88 分落在良好区间（≥75 <90）：单条 error 只扣 12 分，不该直接判不及格
	if strings.Compare(s.Grade, GradeGood) != 0 {
		t.Fatalf(`88 分应为良好，实际 %s`, s.Grade)
	}
}

func TestScoreCategoryCap(t *testing.T) {
	// 10 个挂载点同时 error：若不封顶会扣 120 分，被封在 disk 上限
	items := make([]*Item, 0, 10)
	for i := 0; i < 10; i++ {
		items = append(items, &Item{Category: CategoryDisk, Level: LevelError})
	}
	s := scoreOf(items, false)
	if s.Deduction != CategoryCap[CategoryDisk] {
		t.Fatalf(`同类扣分应封顶为 %d，实际 %d`, CategoryCap[CategoryDisk], s.Deduction)
	}
	if len(s.Dimensions) != 1 || !s.Dimensions[0].Capped {
		t.Fatalf(`期望单维度且标记 capped: %+v`, s.Dimensions)
	}
}

func TestScoreTotalClampedAtZero(t *testing.T) {
	// 每类都堆满 error，让各类各自触顶（单条 12 分，3 条即超 fstab 的 25）
	items := make([]*Item, 0, 15)
	for _, category := range []string{CategoryFstab, CategoryFirewall, CategoryBoot, CategoryDisk, CategoryInode} {
		for i := 0; i < 3; i++ {
			items = append(items, &Item{Category: category, Level: LevelError})
		}
	}
	s := scoreOf(items, false)
	// 五个类别各自触顶合计 125，被夹到 100 → 总分归 0
	capped := CategoryCap[CategoryFstab] + CategoryCap[CategoryFirewall] + CategoryCap[CategoryBoot] +
		CategoryCap[CategoryDisk] + CategoryCap[CategoryInode]
	if capped <= 100 {
		t.Fatalf(`测试前提不成立：各类上限合计 %d 应超过 100`, capped)
	}
	if s.Score != 0 {
		t.Fatalf(`各类全部触顶时总分应为 0（扣分夹到 100），实际 %d`, s.Score)
	}
	if strings.Compare(s.Grade, GradeFail) != 0 {
		t.Fatalf(`0 分应判不及格，实际 %s`, s.Grade)
	}
}

func TestScoreUnsupportedNotAvailable(t *testing.T) {
	s := scoreOf([]*Item{{Category: CategoryFstab, Level: LevelInfo}}, true)
	if s.Available || s.Score != 0 || strings.Compare(s.Grade, GradeUnknown) != 0 {
		t.Fatalf(`采集降级不应给出可用分值: %+v`, s)
	}
}

func TestScoreDimensionsSortedByPenalty(t *testing.T) {
	items := []*Item{
		{Category: CategoryInode, Level: LevelInfo},
		{Category: CategoryFirewall, Level: LevelError},
	}
	s := scoreOf(items, false)
	if len(s.Dimensions) != 2 {
		t.Fatalf(`期望 2 个维度，实际 %d`, len(s.Dimensions))
	}
	if strings.Compare(s.Dimensions[0].Category, CategoryFirewall) != 0 {
		t.Fatalf(`扣分多的维度应排在前，实际 %+v`, s.Dimensions[0])
	}
}

func TestGradeThresholds(t *testing.T) {
	cases := map[int]string{
		100: GradeExcellent, 90: GradeExcellent, 89: GradeGood,
		75: GradeGood, 74: GradePass, 60: GradePass, 59: GradeFail,
	}
	for score, want := range cases {
		if got := gradeOf(score); strings.Compare(got, want) != 0 {
			t.Fatalf(`%d 分应为 %s，实际 %s`, score, want, got)
		}
	}
}
