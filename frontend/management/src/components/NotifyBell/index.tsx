/** 顶栏消息通知铃铛：未读角标轮询 + 消息抽屉（列表 / 全部已读） */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Badge,
  Button,
  Drawer,
  Empty,
  List,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { BellOutlined } from "@ant-design/icons";
import dayjs from "dayjs";
import {
  getNotifyUnread,
  listNotifyMessages,
  markNotifyRead,
} from "@/api/notify";
import type { NotifyLevel, NotifyMessage } from "@/types/notify/response";
import { reportError } from "@/utils/error";

/** 未读角标轮询间隔 */
const UNREAD_POLL_MS = 60_000;

/** 级别展示配置（角标颜色 / 标签） */
const LEVEL_META: Record<NotifyLevel, { color: string; label: string }> = {
  info: { color: "processing", label: "信息" },
  warn: { color: "warning", label: "警告" },
  error: { color: "error", label: "错误" },
};

/** 时间展示：当天显示时分秒，否则带日期 */
function formatTime(unix: number): string {
  const t = dayjs.unix(unix);
  return t.isSame(dayjs(), "day")
    ? t.format("HH:mm:ss")
    : t.format("MM-DD HH:mm");
}

export default function NotifyBell() {
  const [unread, setUnread] = useState(0);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [messages, setMessages] = useState<NotifyMessage[]>([]);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  /** 拉取未读数（失败静默：轮询失败不应打扰用户） */
  const refreshUnread = useCallback(() => {
    getNotifyUnread()
      .then((r) => setUnread(r.count))
      .catch(() => undefined);
  }, []);

  /** 打开抽屉时拉取消息列表并全部标记已读（未读角标同步清零） */
  const openDrawer = useCallback(() => {
    setOpen(true);
    setLoading(true);
    listNotifyMessages()
      .then((r) => {
        setMessages(r.list);
        if (r.unread > 0) {
          markNotifyRead(0)
            .then(() => setUnread(0))
            .catch(() => undefined);
        }
      })
      .catch((e) => reportError(e, "获取消息失败"))
      .finally(() => setLoading(false));
  }, []);

  /** 挂载后轮询未读数 */
  useEffect(() => {
    refreshUnread();
    pollRef.current = setInterval(refreshUnread, UNREAD_POLL_MS);
    return () => {
      if (pollRef.current) {
        clearInterval(pollRef.current);
      }
    };
  }, [refreshUnread]);

  return (
    <>
      <Tooltip title="消息通知">
        <button
          type="button"
          className="gpt-icon-button"
          onClick={openDrawer}
          aria-label="消息通知"
        >
          <Badge count={unread} size="small" offset={[2, -2]}>
            <BellOutlined style={{ fontSize: 16 }} />
          </Badge>
        </button>
      </Tooltip>
      <Drawer
        title="消息通知"
        width={380}
        open={open}
        onClose={() => setOpen(false)}
        extra={
          <Button
            size="small"
            onClick={async () => {
              await markNotifyRead(0).catch(() => undefined);
              setMessages((prev) => prev.map((m) => ({ ...m, read: true })));
              setUnread(0);
            }}
          >
            全部已读
          </Button>
        }
      >
        <List
          loading={loading}
          dataSource={messages}
          locale={{ emptyText: <Empty description="暂无消息" /> }}
          renderItem={(m) => (
            <List.Item>
              <List.Item.Meta
                avatar={
                  <Tag color={LEVEL_META[m.level]?.color ?? "processing"}>
                    {LEVEL_META[m.level]?.label ?? "信息"}
                  </Tag>
                }
                title={
                  <Typography.Text
                    strong={!m.read}
                    type={m.read ? "secondary" : undefined}
                  >
                    {m.title}
                  </Typography.Text>
                }
                description={
                  <>
                    {m.content && (
                      <Typography.Paragraph
                        type={m.read ? "secondary" : undefined}
                        style={{ marginBottom: 4, whiteSpace: "pre-wrap" }}
                      >
                        {m.content}
                      </Typography.Paragraph>
                    )}
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {formatTime(m.created_at)}
                    </Typography.Text>
                  </>
                }
              />
            </List.Item>
          )}
        />
      </Drawer>
    </>
  );
}
