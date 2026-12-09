// toolcall_test.go 体检项处理动作的分配口径：带配置动作的项不给页面跳转
// （前端渲染「去配置」弹窗），无配置项按类别补功能页入口。
package systemcheck

import (
	"strings"
	"testing"
)

// TestToolCallAdviceSkipsConfigItems 配置动作优先：带 Config 的项不再补
// tool_call（一个项只给一个主动作），info 级别照旧不补。
func TestToolCallAdviceSkipsConfigItems(t *testing.T) {
	items := []*Item{
		{Category: CategoryLog, Level: LevelWarning, Config: ConfigActionJournal},
		{Category: CategoryDisk, Level: LevelWarning},
		{Category: CategoryDocker, Level: LevelInfo, Config: ConfigActionDockerLog},
	}
	out := ToolCallAdvice(items)
	if strings.Compare(out[0].ToolCall, ``) != 0 {
		t.Errorf("带配置动作的项不应再补页面跳转: %q", out[0].ToolCall)
	}
	if strings.Compare(out[1].ToolCall, `/manager/file`) != 0 {
		t.Errorf("无配置项应按类别补功能页入口: %q", out[1].ToolCall)
	}
	if strings.Compare(out[2].ToolCall, ``) != 0 {
		t.Errorf("info 级别本就不补跳转，配置动作也不改变这一点: %q", out[2].ToolCall)
	}
}

// TestJournalItemsCarryConfigAction 日志体积项的可配置标注：超过提醒 / 告警线
// 时携带 journal 配置动作（面板内直接配上限），正常体积不给。
func TestJournalItemsCarryConfigAction(t *testing.T) {
	item := journalLevelItem(journalState{Size: JournalWarnBytes + 1})
	if strings.Compare(item.Level, LevelWarning) != 0 || strings.Compare(item.Config, ConfigActionJournal) != 0 {
		t.Fatalf("超提醒线应为 warning + 可配置: %+v", item)
	}
	item = journalLevelItem(journalState{Size: JournalErrorBytes + 1})
	if strings.Compare(item.Level, LevelError) != 0 || strings.Compare(item.Config, ConfigActionJournal) != 0 {
		t.Fatalf("超告警线应为 error + 可配置: %+v", item)
	}
	item = journalLevelItem(journalState{Size: 1 << 20})
	if strings.Compare(item.Level, LevelOK) != 0 || strings.Compare(item.Config, ``) != 0 {
		t.Fatalf("正常体积应为 ok 且无配置动作: %+v", item)
	}
}
