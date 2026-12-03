/** 容器终端入口：登录态签发票据后新标签页打开全屏终端 */
import { message } from "antd";
import { createDockerTerminalTicket } from "@/api/container";
import { reportError } from "@/utils/error";
import type { DockerContainerItem } from "@/types/container/response";

export function useContainerTerminal() {
  return async (r: DockerContainerItem) => {
    try {
      const ticket = await createDockerTerminalTicket(r.id);
      const base = import.meta.env.BASE_URL || "/";
      const url = `${location.origin}${base}#/docker/terminal/${encodeURIComponent(ticket.name)}?ticket=${encodeURIComponent(ticket.ticket)}&name=${encodeURIComponent(ticket.name)}`;
      window.open(url, "_blank", "noopener");
    } catch (err) {
      message.error(reportError(err, "发起终端连接失败"));
    }
  };
}
