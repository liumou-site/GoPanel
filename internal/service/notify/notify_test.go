package notify

// notify_test.go 站内消息服务的发布 / 列表 / 未读 / 已读与环形丢弃语义。

import (
	"strings"
	"testing"

	notifydata "cnb.cool/liumou.site/GoPanel/internal/model/notify"
)

func TestPublishAndList(t *testing.T) {
	svc := NewService()
	svc.Publish(notifydata.LevelInfo, `m1`, `c1`)
	svc.Publish(notifydata.LevelError, `m2`, `c2`)
	svc.Publish(notifydata.LevelWarn, `m3`, ``)

	list := svc.List(0, 0)
	if list.Total != 3 || list.Unread != 3 {
		t.Fatalf("应有 3 条未读，实际 total=%d unread=%d", list.Total, list.Unread)
	}
	// 倒序：最新在前；ID 自增
	if list.List[0].Title != `m3` || list.List[0].ID != 3 {
		t.Fatalf("列表应倒序且 ID 自增，实际首条 %q(id=%d)", list.List[0].Title, list.List[0].ID)
	}
	// 级别归一化：未知级别回退 info
	msg := svc.Publish(`奇怪级别`, `m4`, ``)
	if msg.Level != notifydata.LevelInfo {
		t.Fatalf("未知级别应归一为 info，实际 %q", msg.Level)
	}
	// since 增量拉取：只取 ID > since 的消息
	since := svc.List(2, 0)
	if len(since.List) != 2 || since.List[0].Title != `m4` {
		t.Fatalf("since=2 应只含 m4/m3，实际 %+v", since.List)
	}
	// limit 截断
	limited := svc.List(0, 2)
	if len(limited.List) != 2 {
		t.Fatalf("limit=2 应只返回 2 条，实际 %d", len(limited.List))
	}
}

func TestMarkRead(t *testing.T) {
	svc := NewService()
	m1 := svc.Publish(notifydata.LevelInfo, `a`, ``)
	svc.Publish(notifydata.LevelInfo, `b`, ``)

	// 单条已读
	res := svc.MarkRead(m1.ID)
	if res.Marked != 1 || res.Unread != 1 {
		t.Fatalf("单条已读应 marked=1 unread=1，实际 %+v", res)
	}
	// 重复标记不计数
	if res := svc.MarkRead(m1.ID); res.Marked != 0 {
		t.Fatalf("重复标记不应计数，实际 %+v", res)
	}
	// 全部已读
	if res := svc.MarkRead(0); res.Marked != 1 || res.Unread != 0 {
		t.Fatalf("全部已读应处理剩余 1 条，实际 %+v", res)
	}
	if svc.UnreadCount() != 0 {
		t.Fatal("全部已读后未读应为 0")
	}
	// 已读状态保留在列表中
	list := svc.List(0, 0)
	if !list.List[1].Read || list.List[1].ID != m1.ID {
		t.Fatalf("已读状态应保留（倒序首条后的 m1），实际 %+v", list.List)
	}
}

func TestRingBufferDropsOldest(t *testing.T) {
	svc := NewService()
	for i := 0; i < maxMessages+10; i++ {
		svc.Publish(notifydata.LevelInfo, strings.Repeat(`x`, 1), ``)
	}
	list := svc.List(0, 0)
	if list.Total != maxMessages {
		t.Fatalf("超出上限应丢弃最旧，保留 %d 条，实际 %d", maxMessages, list.Total)
	}
	// 最旧的 ID=1..10 被丢弃：缓冲内最小 ID 应为 11
	oldest := list.List[len(list.List)-1]
	if oldest.ID != 11 {
		t.Fatalf("最旧保留条目 ID 应为 11，实际 %d", oldest.ID)
	}
}
