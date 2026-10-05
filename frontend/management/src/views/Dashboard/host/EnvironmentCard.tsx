/** 宿主机运行环境卡片：操作系统、CPU 型号、主机名、默认 IP 等 */
import { Card, Col, Row, Tooltip } from "antd";
import { useTicker } from "@/hooks/useTicker";
import type { HostEnvironment } from "@/types/system/response";
import InfoItem from "./InfoItem";
import { formatDuration, formatUnixTime, liveDuration } from "./duration";

interface Props {
  env?: HostEnvironment | null; /** 主机环境信息（可选） */
  loading?: boolean; /** 加载中状态（可选） */
  /** 环境信息采集时刻（Unix 毫秒），用于按本地时钟推算当前时长 */
  sampledAt?: number;
}

/** 各网卡 IPv4 列表的悬浮文本 */
function localIPTip(env?: HostEnvironment | null): string | undefined {
  if (!env?.local_ips?.length) return undefined;
  return env.local_ips.map((i) => `${i.nic}: ${i.address}`).join("\n");
}

export default function EnvironmentCard({ env, loading, sampledAt }: Props) {
  const tip = localIPTip(env);
  // 每秒重渲染一次，配合 liveDuration 让两个时长字段本地走秒
  const now = useTicker(1000);
  const uptime = liveDuration(env?.uptime, sampledAt, now);
  const procUptime = liveDuration(env?.proc_uptime, sampledAt, now);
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
            label="开机时长"
            value={formatDuration(uptime)}
            tip={formatUnixTime(env?.boot_time)}
          />
          <InfoItem label="面板运行时长" value={formatDuration(procUptime)} />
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
