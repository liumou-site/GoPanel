/** 端口监控的采集 / 防火墙告警条 */

import { Alert } from "antd";
import type { PortListResult } from "@/types/port/response";

interface PortAlertsProps {
  data: PortListResult | null; /** 端口列表数据（必填，含采集与防火墙状态） */
}

export default function PortAlerts({ data }: PortAlertsProps) {
  if (!data) return null;
  return (
    <>
      {!data.collect_ok && (
        <Alert
          type="warning"
          showIcon
          className="pm-alert"
          message={data.collect_msg || "未采集到监听端口信息"}
          description="如需读取进程信息，请确保面板以 root 运行；容器部署时请挂载宿主机根目录（/:/host:ro,rslave）并设置 NGING_HOST_ROOT=/host"
        />
      )}
      {data.firewall && !data.firewall.enabled && (
        <Alert
          type="info"
          showIcon
          className="pm-alert"
          message="防火墙未启用或未检测到，端口放行状态不可用"
          description={
            data.firewall.message || "端口仍会正常展示，仅缺少防火墙放行标注"
          }
        />
      )}
    </>
  );
}
