/** 服务管理页的环境提示：systemd 不可用 / 容器转发模式 */

import { Alert } from "antd";
import type { ServiceEnvironment } from "@/types/services/response";

interface ServicesAlertsProps {
  env: ServiceEnvironment | undefined; /** 服务运行环境信息（必填） */
}

export default function ServicesAlerts({ env }: ServicesAlertsProps) {
  return (
    <>
      {env && !env.systemd && (
        <Alert
          type="warning"
          showIcon
          message="systemd 不可用"
          description={
            env.hint || "当前环境未检测到 systemd，服务状态与操作不可用"
          }
          style={{ marginBottom: 16 }}
        />
      )}
      {env?.in_container && env.systemd && (
        <Alert
          type="info"
          showIcon
          message="容器模式：命令将转发至宿主机执行"
          style={{ marginBottom: 16 }}
        />
      )}
    </>
  );
}
