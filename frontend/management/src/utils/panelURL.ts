/**
 * 面板访问地址与节点注册命令文本
 *
 * 「注册命令」里的地址必须取**当前浏览器实际访问的地址**：反代部署、自定义前缀
 * （VITE_BASE=/admin/）、纯 IP + 端口等各种形态下，只有浏览器自己知道哪个地址真的能通，
 * 后台无法凭空推断。
 */

/**
 * 当前面板访问地址（不带尾斜杠）。
 * 例：http://10.0.0.1:12395 、https://panel.example.com/admin
 */
export function currentPanelURL(): string {
  const base = (import.meta.env.BASE_URL || "/").replace(/\/+$/, "");
  return window.location.origin + base;
}

/**
 * 节点注册命令：在主节点之外的那台机器（子节点）上执行，即完成接入。
 *
 * 与面板「本机接入」表单写的是同一份数据（见后端 service/nodeagent.SetJoin），
 * 区别只是入口：这条命令可在子节点未登录时直接执行。
 */
export function buildNodeJoinCommand(master: string, token: string): string {
  return `gopanel -node-join=${master} -node-token=${token}`;
}
