/** 顶栏消息通知铃铛：未读角标轮询 + 未读抽屉（仅未读、最多 5 条，历史进通知中心） */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Badge,
  Button,
  Drawer,
  Empty,
  List,
  Space,
  Tooltip,
  Typography,
  message,
} from "antd";
import { BellOutlined, CheckOutlined, RightOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import {
  getNotifyUnread,
  listNotifyMessages,
  markNotifyRead,
} from "@/api/notify";
import type { NotifyMessage } from "@/types/notify/response";
import { reportError } from "@/utils/error";
import { NotifyLevelTag, NotifyNodeTag } from "@/utils/notify";

/** 未读角标轮询间隔 */
const UNREAD_POLL_MS = 60_000;

/** 抽屉最多展示的未读条数（更多去通知中心） */
const MAX_UNREAD_SHOWN = 5;

/** 时间展示：当天显示时分秒，否则带日期 */
function formatTime(unix: number): string {
  const t = dayjs.unix(unix);
  return t.isSame(dayjs(), "day")
    ? t.format("HH:mm:ss")
    : t.format("MM-DD HH:mm");
}

export default function NotifyBell() {
  const navigate = useNavigate();
  const [unread, setUnread] = useState(0);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [messages, setMessages] = useState<NotifyMessage[]>([]);
  // 多节点部署下每条消息前置节点标签；单机不显示（所有消息都来自本机）
  const [multiNode, setMultiNode] = useState(false);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  /** 拉取未读数（失败静默：轮询失败不应打扰用户） */
  const refreshUnread = useCallback(() => {
    // 页面在后台时不轮询未读数
    if (document.hidden) return;
    getNotifyUnread()
      .then((r) => setUnread(r.count))
      .catch(() => undefined);
  }, []);

  /** 拉取未读列表（只取未读、最多 5 条） */
  const loadUnread = useCallback(() => {
    setLoading(true);
    listNotifyMessages({ page: 1, size: MAX_UNREAD_SHOWN, read: "unread" })
      .then((r) => {
        setMessages(r.list);
        setUnread(r.unread);
        setMultiNode(!!r.multi_node);
      })
      .catch((e) => reportError(e, "获取未读通知失败"))
      .finally(() => setLoading(false));
  }, []);

  /** 打开抽屉刷新未读；不自动已读，已读动作显式进行（通知中心统一纳管） */
  const openDrawer = useCallback(() => {
    setOpen(true);
    loadUnread();
  }, [loadUnread]);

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

  /** 标记单条已读：从列表移除并同步角标 */
  const handleRead = async (m: NotifyMessage) => {
    try {
      const res = await markNotifyRead(m.id);
      setMessages((prev) => prev.filter((it) => it.id !== m.id));
      setUnread(res.unread);
    } catch (err) {
      message.error(reportError(err, "标记已读失败"));
    }
  };

  /** 全部已读（清空抽屉与角标） */
  const handleReadAll = async () => {
    try {
      const res = await markNotifyRead(0);
      setMessages([]);
      setUnread(res.unread);
    } catch (err) {
      message.error(reportError(err, "全部已读失败"));
    }
  };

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
        title="未读通知"
        size={380}
        open={open}
        onClose={() => setOpen(false)}
        extra={
          <Button size="small" onClick={handleReadAll} disabled={unread === 0}>
            全部已读
          </Button>
        }
        footer={
          <Button
            type="link"
            block
            onClick={() => {
              setOpen(false);
              navigate("/manager/notify-center");
            }}
          >
            进入通知中心查看全部 <RightOutlined />
          </Button>
        }
      >
        <List
          loading={loading}
          dataSource={messages}
          locale={{ emptyText: <Empty description="暂无未读通知" /> }}
          renderItem={(m) => (
            <List.Item
              actions={[
                <Tooltip title="标为已读" key="read">
                  <Button
                    type="text"
                    size="small"
                    icon={<CheckOutlined />}
                    onClick={() => handleRead(m)}
                  />
                </Tooltip>,
              ]}
            >
              <List.Item.Meta
                avatar={<NotifyLevelTag level={m.level} />}
                title={
                  <Space size={6}>
                    {multiNode && <NotifyNodeTag msg={m} />}
                    <Typography.Text strong>{m.title}</Typography.Text>
                  </Space>
                }
                description={
                  <>
                    {m.content && (
                      <Typography.Paragraph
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
        {unread > MAX_UNREAD_SHOWN && (
          <Typography.Text
            type="secondary"
            style={{ fontSize: 12, display: "block", textAlign: "center" }}
          >
            仅显示最新 {MAX_UNREAD_SHOWN} 条未读，其余请在通知中心查看
          </Typography.Text>
        )}
      </Drawer>
    </>
  );
}
