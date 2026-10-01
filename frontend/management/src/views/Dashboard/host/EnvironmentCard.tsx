/** 宿主机运行环境卡片：操作系统、CPU 型号、主机名、默认 IP 等 */
import { Card, Col, Row, Tag, Tooltip } from "antd";
import type { HostEnvironment } from "@/types/system/response";
import InfoItem from "./InfoItem";
import { formatDuration, formatUnixTime } from "./duration";

interface Props {
  env?: HostEnvironment | null; /** 主机环境信息（可选） */
  loading?: boolean; /** 加载中状态（可选） */
}

/** 各网卡 IPv4 列表的悬浮文本 */
function localIPTip(env?: HostEnvironment | null): string | undefined {
  if (!env?.local_ips?.length) return undefined;
  return env.local_ips.map((i) => `${i.nic}: ${i.address}`).join("\n");
}

export default function EnvironmentCard({ env, loading }: Props) {
  const tip = localIPTip(env);
  return (
    <Card title="运行环境" loading={loading} size="small">
      <Row gutter={[8, 0]}>
        <Col xs={24} md={12}>
          <InfoItem label="操作系统" value={env?.os} />
          <InfoItem
            label="内核版本"
            value={env?.kernel}
            tip={env?.arch ? `架构：${env.arch}` : undefined}
          />
          <InfoItem
            label="CPU 型号"
            value={env?.cpu_model}
            tip={env?.cpu_cores ? `${env.cpu_cores} 逻辑核心` : undefined}
          />
          <InfoItem label="CPU 核心" value={env?.cpu_cores} />
          <InfoItem label="主机名" value={env?.hostname} />
        </Col>
        <Col xs={24} md={12}>
          <InfoItem label="默认 IP" value={env?.default_ip} tip={tip} />
          <InfoItem label="出口网卡" value={env?.default_nic} />
          <InfoItem
            label="运行环境"
            value={
              env ? (
                <Tag color={env.in_container ? "blue" : "green"}>
                  {env.in_container ? "容器" : "物理机 / 虚拟机"}
                </Tag>
              ) : (
                "-"
              )
            }
          />
          <InfoItem
            label="开机时长"
            value={formatDuration(env?.uptime)}
            tip={formatUnixTime(env?.boot_time)}
          />
          <InfoItem
            label="面板运行时长"
            value={formatDuration(env?.proc_uptime)}
          />
        </Col>
      </Row>
      {env?.go_version ? (
        <div className="host-metric__extra">
          <Tooltip
            title={env.os_family ? `发行版标识：${env.os_family}` : undefined}
          >
            <span>运行时：{env.go_version}</span>
          </Tooltip>
        </div>
      ) : null}
    </Card>
  );
}
