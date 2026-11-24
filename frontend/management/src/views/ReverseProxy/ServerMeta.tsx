/** 网站服务类型展示映射与落盘目标键解析（自 ServerStatusCard 拆分，状态卡片与站点详情共用） */
import { Tag } from "antd";
import type { WebServerTarget } from "@/types/manager/network/proxy";

/** 服务类型展示映射 */
export const serverMeta: Record<string, { label: string; color: string }> = {
  nginx: { label: "NGINX", color: "green" },
  openresty: { label: "OpenResty", color: "purple" },
  caddy: { label: "Caddy", color: "blue" },
};

/** 服务展示顺序 */
export const serverOrder = ["nginx", "openresty", "caddy"] as const;

/** 落盘目标展示名：容器形态标出容器名，便于同名服务多实例时区分 */
export function webServerTargetLabel(t: WebServerTarget): string {
  return t.run_mode === "docker"
    ? `${t.display_name}（容器 ${t.container || t.container_id || "-"}）`
    : `${t.display_name}（宿主机）`;
}

/** 落盘目标键拆解（kind@run_mode[:container]，如 nginx@native / openresty@docker:openresty） */
export function parseDeployTarget(key: string): {
  kind: string;
  runMode: string;
  container: string;
} {
  const [kind, rest = ""] = key.split("@");
  const [runMode = "", container = ""] = rest.split(":");
  return { kind, runMode, container };
}

/** 站点所属服务类型标签：服务名 + 运行形态标注（未落盘的遗留草稿显示灰色占位） */
export function DeployTargetTag({ target }: { target: string }) {
  if (!target) return <Tag>未落盘</Tag>;
  const { kind, runMode, container } = parseDeployTarget(target);
  const meta = serverMeta[kind];
  const mode =
    runMode === "docker"
      ? `容器 ${container}`
      : runMode === "native"
        ? "宿主机"
        : "";
  return (
    <Tag color={meta?.color || "default"}>
      {meta?.label || kind}
      {mode ? `（${mode}）` : ""}
    </Tag>
  );
}
