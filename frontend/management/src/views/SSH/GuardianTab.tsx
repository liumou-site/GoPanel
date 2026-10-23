/**
 * SSH 守护标签页（基于 ssh-guardian，内置面板进程的功能模块）
 *
 * 监控循环在面板进程内运行（无独立 systemd 服务）：监控 sshd 服务运行 /
 * 端口监听 / 配置完整性，异常自动重启并还原配置（多版本备份）。
 * 面板重启后按开关状态自动恢复监控。
 *
 * 支持手动指定 SSH 服务名与 SSH 配置源目录（留空 = 按环境自动探测）：
 * 提交前可先校验（POST /ssh/guardian/validate），服务端在开启 / 应用参数时
 * 会再严格校验一次 —— 服务须在系统中真实存在；配置源目录须为守护库支持的
 * 形态（编译安装前缀或 /etc/ssh），且配置语法可通过 sshd -t。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Divider,
  Popconfirm,
  Space,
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
  validateSSHGuardian,
} from "@/api/ssh_guardian";
import type { SSHGuardianStatus } from "@/types/ssh/guardian";
import { reportError } from "@/utils/error";
import GuardianCustomForm from "./GuardianCustomForm";
import GuardianStatusCard from "./GuardianStatusCard";
import "./ssh.css";

export default function GuardianTab() {
  const [status, setStatus] = useState<SSHGuardianStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState("");
  const [logs, setLogs] = useState<string>("");
  const [logsOpen, setLogsOpen] = useState(false);
  const [service, setService] = useState("");
  const [sourceDir, setSourceDir] = useState("");
  const [checking, setChecking] = useState(false);
  const [checkErrors, setCheckErrors] = useState<string[]>([]);
  // 表单仅在首次加载时回填，避免刷新状态覆盖用户正在编辑的内容
  const filled = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const next = await getSSHGuardian();
      setStatus(next);
      if (!filled.current) {
        setService(next.custom_service || "");
        setSourceDir(next.custom_source_dir || "");
        filled.current = true;
      }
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
      setCheckErrors([]);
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

  // 提交参数：自定义项留空表示自动探测；间隔沿用当前值，避免重启时被重置
  const currentParams = () => ({
    interval: status?.interval,
    service: service.trim(),
    source_dir: sourceDir.trim(),
  });

  const check = async () => {
    setChecking(true);
    try {
      const res = await validateSSHGuardian({
        service: service.trim(),
        source_dir: sourceDir.trim(),
      });
      setCheckErrors(res.errors || []);
      if (res.valid) message.success("校验通过");
    } catch (err) {
      setCheckErrors([reportError(err, "校验失败")]);
    } finally {
      setChecking(false);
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
        message="当前环境不支持 SSH 守护"
        description="面板直接运行在宿主机上，若仍提示不可用，请确认已安装 systemd 且面板以 root 权限运行。"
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
        message="开启后将在面板进程内守护宿主机 sshd（无需独立服务）"
        description="自动监控 SSH 服务运行状态、端口监听与配置文件完整性；服务异常时自动重启，配置损坏时自动还原，并保留多版本备份。面板重启后自动恢复监控。"
      />
      <GuardianStatusCard status={status} onShowLogs={showLogs} />
      <Divider titlePlacement="start" plain style={{ marginTop: 20 }}>
        SSH 服务与配置路径
      </Divider>
      <GuardianCustomForm
        status={status}
        service={service}
        sourceDir={sourceDir}
        checking={checking}
        checkErrors={checkErrors}
        filled={filled.current}
        onServiceChange={setService}
        onSourceDirChange={setSourceDir}
        onCheck={check}
      />
      <Space style={{ marginTop: 16 }} wrap>
        {status.enabled ? (
          <>
            <Popconfirm
              title="关闭 SSH 守护？"
              description="停止面板内的监控循环；配置与备份会保留，可随时重新开启"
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
              onClick={() =>
                act("restart", () => restartSSHGuardian(currentParams()))
              }
            >
              应用并重启监控
            </Button>
          </>
        ) : (
          <Button
            type="primary"
            loading={acting === "enable"}
            icon={<CaretRightOutlined />}
            onClick={() =>
              act("enable", () => enableSSHGuardian(currentParams()))
            }
          >
            开启守护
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
