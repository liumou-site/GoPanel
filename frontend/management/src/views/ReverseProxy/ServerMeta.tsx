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

/**
 * 部署服务的可用性提示：后端在提交前会拦下「服务没跑 / 配置目录不可写」
 * （见 internal/service/proxy/site_target_check.go），但站点表单里同时刻能选出
 * 多个目标，「哪个不能用」得当场说清 —— 否则用户填完整个表单才在提交时被拦，
 * 又得回来重选。服务选择步与信息步的只读展示共用本提示。
 */
export function targetWarning(targets: WebServerTarget[]): string | undefined {
  const bad = targets.filter((t) => !t.running || !t.writable);
  if (bad.length === 0) return undefined;
  // 用带形态/容器名的展示名：宿主机 NGINX 与容器 NGINX 同名，
  // 只写 display_name 会和上方「可落盘目标」里可用状态矛盾。
  const names = Array.from(
    new Set(bad.map((t) => webServerTargetLabel(t))),
  ).join("、");
  return `${names} 当前不可用（未运行或配置目录不可写），选中后会被拦截，请先启动服务`;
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
