/**
 * SSH 守护标签页（基于 ssh-guardian）
 *
 * 以独立 systemd 服务（ssh-guardian.service）守护宿主机 sshd：
 * 监控服务运行 / 端口监听 / 配置完整性，异常自动重启并还原配置（多版本备份）。
 * 仅宿主机安装的面板可用；容器部署时显示不可用提示。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Popconfirm,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CaretRightOutlined,
  PauseOutlined,
  ReloadOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import {
  disableSSHGuardian,
  enableSSHGuardian,
  getSSHGuardian,
  getSSHGuardianLogs,
  restartSSHGuardian,
} from "@/api/ssh";
import type { SSHGuardianStatus } from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import "./ssh.css";

export default function GuardianTab() {
  const [status, setStatus] = useState<SSHGuardianStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState("");
  const [logs, setLogs] = useState<string>("");
  const [logsOpen, setLogsOpen] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setStatus(await getSSHGuardian());
    } catch (err) {
      message.error(reportError(err, "读取 SSH 守护状态失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const act = async (name: string, fn: () => Promise<unknown>) => {
    setActing(name);
    try {
      const next = (await fn()) as SSHGuardianStatus | void;
      if (next && typeof next === "object" && "available" in next) {
        setStatus(next);
      } else {
        await load();
      }
      message.success("操作成功");
      if (logsOpen) {
        setLogs((await getSSHGuardianLogs()).logs || "");
      }
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setActing("");
    }
  };

  const showLogs = async () => {
    setLogsOpen(true);
    try {
      const res = await getSSHGuardianLogs();
      setLogs(res.logs || "");
    } catch (err) {
      message.error(reportError(err, "读取日志失败"));
    }
  };

  if (!status) {
    return (
      <Card size="small" loading={loading}>
        <Typography.Text type="secondary">加载中…</Typography.Text>
      </Card>
    );
  }

  if (!status.available) {
    return (
      <Alert
        type="info"
        showIcon
        message="SSH 守护功能仅宿主机安装的面板可用"
        description="当前为容器部署，面板无法管理宿主机 systemd 服务。请使用宿主机方式安装面板后开启。"
      />
    );
  }

  return (
    <Card
      size="small"
      title="SSH 守护（ssh-guardian）"
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          onClick={load}
          loading={loading}
        >
          刷新
        </Button>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="开启后将以独立 systemd 服务守护宿主机 sshd"
        description="自动监控 SSH 服务运行状态、端口监听与配置文件完整性；服务异常时自动重启，配置损坏时自动还原，并保留多版本备份。"
      />
      <Descriptions size="small" column={2} bordered>
        <Descriptions.Item label="服务安装">
          {status.registered ? (
            <Tag color="green">已安装</Tag>
          ) : (
            <Tag>未安装</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="运行状态">
          {status.running ? (
            <Tag color="green">运行中</Tag>
          ) : (
            <Tag color={status.registered ? "orange" : "default"}>
              {status.active_state || "已停止"}
            </Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="开机自启">
          {status.enabled ? <Tag color="green">已开启</Tag> : <Tag>未开启</Tag>}
        </Descriptions.Item>
        <Descriptions.Item label="检测间隔">
          {status.interval} 秒
        </Descriptions.Item>
        <Descriptions.Item label="运行时长">
          {status.uptime || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="日志">
          <Button
            type="link"
            size="small"
            style={{ paddingInline: 0 }}
            onClick={showLogs}
          >
            查看最近日志
          </Button>
        </Descriptions.Item>
      </Descriptions>
      <Space style={{ marginTop: 16 }} wrap>
        {status.running ? (
          <>
            <Popconfirm
              title="关闭 SSH 守护？"
              description="停止 ssh-guardian 服务并取消开机自启；配置与备份会保留，可随时重新开启"
              onConfirm={() => act("disable", () => disableSSHGuardian())}
            >
              <Button
                danger
                loading={acting === "disable"}
                icon={<PauseOutlined />}
              >
                关闭守护
              </Button>
            </Popconfirm>
            <Button
              loading={acting === "restart"}
              icon={<SyncOutlined />}
              onClick={() => act("restart", () => restartSSHGuardian())}
            >
              重启守护
            </Button>
          </>
        ) : (
          <Button
            type="primary"
            loading={acting === "enable"}
            icon={<CaretRightOutlined />}
            onClick={() => act("enable", () => enableSSHGuardian())}
          >
            {status.registered ? "启动守护" : "开启守护"}
          </Button>
        )}
      </Space>
      {logsOpen && (
        <div style={{ marginTop: 16 }}>
          <Typography.Text strong>最近日志</Typography.Text>
          <pre
            className="ssh-key-block"
            style={{ maxHeight: 320, overflow: "auto", whiteSpace: "pre-wrap" }}
          >
            {logs}
          </pre>
        </div>
      )}
    </Card>
  );
}
