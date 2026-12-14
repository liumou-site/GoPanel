/** 单个服务卡片：状态标签 + 生命周期 / 在线安装 / 封禁概览入口 + 配置区块 */

import { Button, Card, Space, Tag } from "antd";
import { CloudDownloadOutlined, ReloadOutlined } from "@ant-design/icons";
import type { ServiceAction, ServiceStatus } from "@/types/services/response";
import ServiceActions from "./ServiceActions";
import ServiceConfig from "./ServiceConfig";
import {
  ServiceEnabledTag,
  ServiceStateTag,
  formatVersion,
} from "./ServiceStateTag";

interface ServiceCardProps {
  /** 服务状态（必填） */
  status: ServiceStatus;
  /** 生命周期操作进行中（必填） */
  busy: boolean;
  /** 安装任务创建中（必填） */
  installing: boolean;
  /** 生命周期操作回调（必填） */
  onRun: (action: ServiceAction, label: string) => void;
  /** 点击在线安装回调（必填） */
  onInstall: () => void;
  /** 点击封禁概览回调（仅 fail2ban） */
  onShowJails: () => void;
}

export default function ServiceCard({
  status: s,
  busy,
  installing,
  onRun,
  onInstall,
  onShowJails,
}: ServiceCardProps) {
  const containerName = s.container?.name || s.unit;
  const docker = s.run_mode === "docker";
  return (
    <Card
      size="small"
      title={
        <Space wrap>
          <span>{s.display_name}</span>
          <ServiceStateTag status={s} />
          {s.installed && (
            <Tag color={docker ? "blue" : "default"}>
              {docker ? `容器 ${containerName}` : "宿主机"}
            </Tag>
          )}
          {s.installed && <ServiceEnabledTag enabled={s.enabled} />}
          {s.installed && s.version && <Tag>{formatVersion(s.version)}</Tag>}
        </Space>
      }
      extra={
        <CardExtra
          s={s}
          installing={installing}
          onRun={onRun}
          onInstall={onInstall}
          onShowJails={onShowJails}
        />
      }
    >
      <div
        style={{ color: "var(--text-2)", marginBottom: s.installed ? 12 : 0 }}
      >
        {s.description}
        {s.installed
          ? docker
            ? ` · 容器：${containerName}`
            : ` · 单元：${s.unit}`
          : " · 未检测到服务"}
      </div>
      {s.installed && <ServiceActions status={s} busy={busy} onRun={onRun} />}
      {s.installed && (
        <div style={{ marginTop: 16 }}>
          <ServiceConfig status={s} />
        </div>
      )}
    </Card>
  );
}

/** 卡片右上角操作区：重启 / 在线安装 / 封禁概览 */
function CardExtra({
  s,
  installing,
  onRun,
  onInstall,
  onShowJails,
}: {
  s: ServiceStatus;
  installing: boolean;
  onRun: (action: ServiceAction, label: string) => void;
  onInstall: () => void;
  onShowJails: () => void;
}) {
  const native = s.run_mode !== "docker";
  return (
    <Space size={8}>
      {s.installed && native && s.name === "fail2ban" && (
        <Button size="small" onClick={onShowJails}>
          封禁概览
        </Button>
      )}
      {!s.installed && (
        <Button
          size="small"
          type="primary"
          icon={<CloudDownloadOutlined />}
          loading={installing}
          onClick={onInstall}
        >
          在线安装
        </Button>
      )}
      {s.installed && native && (
        <Button
          size="small"
          icon={<ReloadOutlined />}
          onClick={() => onRun("restart", "重启")}
        >
          重启
        </Button>
      )}
    </Space>
  );
}
