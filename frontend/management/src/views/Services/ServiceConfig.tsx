/**
 * 单个服务的配置区块
 *
 * 组合：运行方式（原生 / Docker 容器）、容器信息、挂载目录映射、
 * 配置文件清单与站点数据表。
 */

import { Descriptions, Divider, Tag } from "antd";
import type { DescriptionsProps } from "antd";
import type { ServiceStatus } from "@/types/services/response";
import ServiceMounts from "./ServiceMounts";
import ServiceConfigFiles from "./ServiceConfigFiles";
import ServiceSites from "./ServiceSites";

interface ServiceConfigProps {
  /** 服务状态（含配置信息，必填） */
  status: ServiceStatus;
}

/** 描述项列表（非空，便于展开运算） */
type DescItems = NonNullable<DescriptionsProps["items"]>;

/** 运行方式描述项 */
function modeItem(docker: boolean): DescItems {
  return [
    {
      key: `mode`,
      label: `运行方式`,
      children: docker ? (
        <Tag color="blue">Docker 容器</Tag>
      ) : (
        <Tag>原生 systemd</Tag>
      ),
    },
  ];
}

/** 容器信息描述项 */
function containerItems(
  container: NonNullable<ServiceStatus["container"]>,
): DescItems {
  return [
    {
      key: `container`,
      label: `容器`,
      children: <code>{container.name}</code>,
    },
    { key: `image`, label: `镜像`, children: <code>{container.image}</code> },
    {
      key: `restart_policy`,
      label: `重启策略`,
      children: (
        <Tag color={container.restart_policy ? `processing` : `default`}>
          {container.restart_policy || `未知`}
        </Tag>
      ),
    },
    {
      key: `state`,
      label: `容器状态`,
      children: (
        <Tag color={container.state === `running` ? `green` : `default`}>
          {container.state}
        </Tag>
      ),
    },
  ];
}

/** 带标题的分隔线（标题靠左、无左外边距） */
function SectionDivider({ title }: { title: React.ReactNode }) {
  return (
    <Divider
      titlePlacement="start"
      styles={{ content: { marginLeft: 0 } }}
      style={{ margin: "16px 0 12px" }}
    >
      <span style={{ fontSize: 13 }}>{title}</span>
    </Divider>
  );
}

export default function ServiceConfig({ status }: ServiceConfigProps) {
  const cfg = status.config;
  if (!cfg) {
    return (
      <div style={{ color: "var(--motrix-text-muted)" }}>未获取到配置信息</div>
    );
  }
  const docker = cfg.mode === `docker` && !!status.container;
  const sites = cfg.sites ?? [];
  const items: DescItems = [...modeItem(docker)];
  if (docker && status.container) {
    items.push(...containerItems(status.container));
  }
  return (
    <div>
      <Descriptions size="small" column={2} items={items} />
      {docker && status.container && (
        <>
          <SectionDivider title="挂载目录映射（宿主机实际目录）" />
          <ServiceMounts mounts={status.container.mounts} />
        </>
      )}
      <SectionDivider title="配置文件" />
      <ServiceConfigFiles
        serviceName={status.name}
        container={status.selected_container}
        files={cfg.files}
        dirs={cfg.site_dirs}
      />
      <SectionDivider title={`站点数据（${sites.length}）`} />
      <ServiceSites sites={sites} />
    </div>
  );
}
