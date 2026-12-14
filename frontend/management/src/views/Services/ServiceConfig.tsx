/**
 * 单个服务的配置区块
 *
 * 展示运行方式（原生 systemd / 容器）、配置文件清单与站点数据表。
 * 容器形态经挂载映射或 Docker API 读取配置，与网站管理的服务探测口径一致。
 */

import { Descriptions, Divider, Tag } from "antd";
import type { DescriptionsProps } from "antd";
import type { ServiceStatus } from "@/types/services/response";
import ServiceConfigFiles from "./ServiceConfigFiles";
import ServiceSites from "./ServiceSites";

interface ServiceConfigProps {
  /** 服务状态（含配置信息，必填） */
  status: ServiceStatus;
}

/** 描述项列表（非空，便于展开运算） */
type DescItems = NonNullable<DescriptionsProps["items"]>;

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
    return <div style={{ color: "var(--text-2)" }}>未获取到配置信息</div>;
  }
  const sites = cfg.sites ?? [];
  const containerName = status.container?.name || status.unit;
  const docker = status.run_mode === "docker";
  const items: DescItems = [
    {
      key: `mode`,
      label: `运行方式`,
      children: (
        <Tag color={docker ? "blue" : "default"}>
          {docker ? `容器 ${containerName}` : "原生 systemd"}
        </Tag>
      ),
    },
  ];
  return (
    <div>
      <Descriptions size="small" column={2} items={items} />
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
