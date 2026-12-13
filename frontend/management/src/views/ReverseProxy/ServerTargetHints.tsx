/**
 * 可落盘目标提示条（自 ServerStatusCard 拆分，控制单文件行数）。
 *
 * 展示 webserver.Targets() 下发的宿主机 / 容器两类目标：
 * 服务检测说明「装没装、跑没跑」，这里说明「站点配置能写到哪里」。
 * 目标不可用（未运行 / 配置目录不可写）时点名原因，避免用户到表单里才被拦。
 */
import { Alert, Space, Tag, Tooltip } from "antd";
import type { WebServerTarget } from "@/types/manager/network/proxy";
import { webServerTargetLabel } from "./ServerMeta";

/** 单个目标的不可用原因（按检测字段拼装，可用时返回空串） */
function targetReason(t: WebServerTarget): string {
  const reasons: string[] = [];
  if (!t.running) reasons.push("服务未运行");
  if (!t.writable) reasons.push("配置目录不可写");
  if (t.warning) reasons.push(t.warning);
  return reasons.join("；");
}

/** 目标提示内容：键、配置目录与版本 */
function targetTip(t: WebServerTarget): string {
  const parts = [t.key];
  if (t.conf_dir) parts.push(`配置目录：${t.conf_dir}`);
  if (t.version) parts.push(`版本：${t.version}`);
  return parts.join(" · ");
}

interface Props {
  targets: WebServerTarget[]; /** 后端下发的可落盘目标（含未安装条目，必填） */
}

export default function ServerTargetHints({ targets }: Props) {
  const installed = targets.filter((t) => t.installed);
  if (targets.length === 0) return null;
  if (installed.length === 0) {
    return (
      <Alert
        type="warning"
        showIcon
        style={{ marginTop: 12 }}
        title="未检测到已安装的网站服务，新增站点前请先安装 NGINX / OpenResty / Caddy"
        description="可到「应用商店」安装，或在「容器管理」用编排启动容器后再回来"
      />
    );
  }
  const unusable = installed.filter((t) => !t.running || !t.writable);
  // 有可用目标时只在标签上标注不可用项，不再用整条黄色告警淹没页面；
  // 所有已安装目标都不可用时才需要整条提示，说明当前无法新增/落盘站点。
  return (
    <div style={{ marginTop: 12 }}>
      <Space size={8} wrap>
        <span style={{ opacity: 0.75, fontSize: 12 }}>可落盘目标：</span>
        {installed.map((t) => {
          const usable = t.running && t.writable;
          return (
            <Tooltip
              key={t.key}
              title={usable ? targetTip(t) : targetReason(t)}
            >
              <Tag color={usable ? "blue" : "default"}>
                {webServerTargetLabel(t)}
                {usable ? "" : "（不可用）"}
              </Tag>
            </Tooltip>
          );
        })}
      </Space>
      {unusable.length === installed.length && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 8 }}
          title="已安装的网站服务均无法落盘站点配置"
          description={unusable
            .map((t) => `${webServerTargetLabel(t)}：${targetReason(t)}`)
            .join("；")}
        />
      )}
    </div>
  );
}
