/** 容器引擎展示标签（数据库实例 / 容器探测共用） */
const ENGINE_LABEL: Record<string, string> = {
  docker: "Docker",
  kiri: "Kiri",
  podman: "Podman",
  nerdctl: "nerdctl",
  lxc: "LXC",
};

/** 引擎名称（owner 非空时带所属用户，便于区分 rootless 引擎） */
export function engineLabel(engine?: string, owner?: string): string {
  const key = String(engine ?? "")
    .trim()
    .toLowerCase();
  if (!key) return "";
  const name = ENGINE_LABEL[key] ?? key;
  const user = String(owner ?? "").trim();
  return user ? `${name} · ${user}` : name;
}

/** 引擎标签颜色（与容器管理页保持同一套视觉口径） */
export function engineColor(engine?: string): string {
  switch (
    String(engine ?? "")
      .trim()
      .toLowerCase()
  ) {
    case "podman":
      return "geekblue";
    case "kiri":
      return "cyan";
    case "lxc":
      return "purple";
    case "nerdctl":
      return "blue";
    default:
      return "default";
  }
}
