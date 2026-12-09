package backup

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseIdList(t *testing.T) {
	cases := []struct {
		in   string
		want []uint
	}{
		{"", nil}, // 空串切出空项，按「全部」语义返回 nil
		{"   ", nil},
		{TargetAll, nil},
		{"1, all, 2", nil},
		{"1,2,3", []uint{1, 2, 3}},
		{" 1 , 2 ", []uint{1, 2}},
		{"0,1,abc,2", []uint{1, 2}}, // 0 与非法项跳过
		{"abc", []uint{}},
	}
	for _, tc := range cases {
		got := ParseIdList(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseIdList(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

func TestBackupPlanIdLists(t *testing.T) {
	m := &BackupPlan{TargetIds: "3,4", AccountIds: TargetAll}
	if got := m.TargetIdList(); !reflect.DeepEqual(got, []uint{3, 4}) {
		t.Fatalf("TargetIdList() = %v", got)
	}
	if got := m.AccountIdList(); got != nil {
		t.Fatalf("AccountIdList() 含 all 应返回 nil，实际 %v", got)
	}
}

func TestBackupPlanTableName(t *testing.T) {
	if got := (BackupPlan{}).TableName(); strings.Compare(got, "backup_plan") != 0 {
		t.Fatalf("TableName = %q", got)
	}
}
