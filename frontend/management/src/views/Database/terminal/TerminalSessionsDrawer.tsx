/** 在线终端会话面板：查看、强制关闭与全部关闭（节点本地会话） */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Drawer,
  Empty,
  Popconfirm,
  Space,
  Tag,
  message,
} from "antd";
import { DeleteOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  closeAllTerminalSessions,
  closeTerminalSession,
  listTerminalSessions,
} from "@/api/database";
import type { DBTerminalSessionView } from "@/types/database/response";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  onClose: () => void;
}

function formatTime(ts: number): string {
  if (!ts) return "-";
  return new Date(ts * 1000).toLocaleString();
}

export default function TerminalSessionsDrawer({ open, onClose }: Props) {
  const [rows, setRows] = useState<DBTerminalSessionView[]>([]);
  const [loading, setLoading] = useState(false);
  const [closing, setClosing] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await listTerminalSessions());
    } catch (err) {
      message.error(reportError(err, "加载终端会话失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) load();
  }, [open, load]);

  const closeOne = async (sid: string) => {
    setClosing(sid);
    try {
      await closeTerminalSession(sid);
      message.success("会话已关闭");
      load();
    } catch (err) {
      message.error(reportError(err, "关闭会话失败"));
    } finally {
      setClosing(null);
    }
  };

  const closeAll = async () => {
    try {
      const res = await closeAllTerminalSessions();
      message.success(`已关闭 ${res.closed} 个会话`);
      load();
    } catch (err) {
      message.error(reportError(err, "关闭全部会话失败"));
    }
  };

  return (
    <Drawer
      title="在线终端会话"
      width={460}
      open={open}
      onClose={onClose}
      extra={
        <Space>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={load}
          >
            刷新
          </Button>
          {rows.length > 0 && (
            <Popconfirm
              title="关闭全部终端会话？"
              description="所有正在使用的数据库终端都会立即断开"
              onConfirm={closeAll}
              okText="全部关闭"
              cancelText="取消"
            >
              <Button size="small" danger>
                全部关闭
              </Button>
            </Popconfirm>
          )}
        </Space>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="节点本地会话"
        description="会话登记在所选节点的面板进程内。窗口意外断开后终端仍保留 30 分钟并支持自动重连；多节点部署请切换到对应节点查看。"
      />
      {rows.length === 0 ? (
        <Empty description="当前没有在线的数据库终端会话" />
      ) : (
        rows.map((row) => (
          <div
            key={row.session_id}
            style={{
              padding: 12,
              marginBottom: 10,
              borderRadius: 10,
              border: "1px solid rgba(255,255,255,0.09)",
              background: "rgba(255,255,255,0.02)",
            }}
          >
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <b style={{ fontSize: 13 }}>{row.name || row.instance_uuid}</b>
              <Tag color="blue">{row.type}</Tag>
              <Tag>{row.from}</Tag>
              <Tag color={row.attached ? "green" : "gold"}>
                {row.attached ? "连接中" : "已脱离"}
              </Tag>
              <Button
                size="small"
                danger
                icon={<DeleteOutlined />}
                loading={closing === row.session_id}
                onClick={() => closeOne(row.session_id)}
                style={{ marginLeft: "auto" }}
              >
                关闭
              </Button>
            </div>
            <div
              style={{
                marginTop: 8,
                fontSize: 12,
                color: "var(--text-3)",
              }}
            >
              <div>会话：{row.session_id}</div>
              <div>开始：{formatTime(row.started_at)}</div>
              <div>最近活动：{formatTime(row.last_seen)}</div>
              {row.cli && <div>客户端：{row.cli}</div>}
            </div>
          </div>
        ))
      )}
    </Drawer>
  );
}
