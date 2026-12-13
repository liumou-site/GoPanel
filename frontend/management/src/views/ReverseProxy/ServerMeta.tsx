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

/** 落盘目标展示名：后端 display_name 已带形态时直接复用，避免容器名重复拼接 */
export function webServerTargetLabel(t: WebServerTarget): string {
  const displayName = t.display_name || t.kind;
  // 宿主机/容器形态由后端 display_name 统一拼接（如 OpenResty（容器 openresty）），
  // 前端兼容旧接口兜底：只有未带形态时才补后缀。
  if (displayName.includes("（宿主机）") || displayName.includes("（容器 ")) {
    return displayName;
  }
  return t.run_mode === "docker"
    ? `${displayName}（容器 ${t.container || t.container_id || "-"}）`
    : `${displayName}（宿主机）`;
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

/**
 * 部署服务可用性提示：只校验当前选中的目标。
 *
 * 多目标场景下未选目标前不应展示「某些服务不可用」的全局警告，
 * 下拉项本身已标注（不可用）；只有用户真正选中不可用目标时才提示。
 */
export function targetWarning(
  targets: WebServerTarget[],
  selected?: string,
): string | undefined {
  if (!selected) return undefined;
  const target = targets.find((t) => t.key === selected);
  if (!target) return "选中的部署服务不存在，请重新选择";
  if (target.running && target.writable) return undefined;
  return `${webServerTargetLabel(target)} 当前不可用（未运行或配置目录不可写），提交会被拦截，请先启动服务`;
}

/** 部署服务的补充说明：编辑态沿用原目标，其余场景提示会即时写盘生效 */
export function targetExtra(
  targets: WebServerTarget[],
  isEdit: boolean,
): string | undefined {
  if (isEdit) return "编辑时沿用原部署目标";
  if (targets.length === 0) {
    return "本机没有已安装的 Web 服务，请先安装 nginx / openresty / caddy";
  }
  if (targets.length === 1) return "仅一个可用服务，已自动绑定";
  return undefined;
}

/** 专家模式语法提示（按部署目标引擎区分追加片段的写法） */
export function engineSyntaxHint(kind: string): string {
  if (kind === "caddy") {
    return "Caddy：写 Caddyfile 指令（站点块上下文），如 header / encode / reverse_proxy";
  }
  if (kind === "openresty") {
    return "OpenResty：写 nginx 指令（server/location 上下文）或 Lua 块，如 proxy_set_header / content_by_lua_block";
  }
  return "nginx：写 nginx 指令（server/location 上下文），如 proxy_set_header / expires";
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
