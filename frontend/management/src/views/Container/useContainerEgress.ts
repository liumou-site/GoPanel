/** 容器“禁止主动出站”开关：只更新单行状态，不触发整表刷新 */
import { useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { message } from "antd";
import { setDockerContainerEgress } from "@/api/container_ops";
import type { DockerContainerItem } from "@/types/container/response";
import { reportError } from "@/utils/error";

export function useContainerEgress(
  setRows: Dispatch<SetStateAction<DockerContainerItem[]>>,
) {
  const [egressLoadingId, setEgressLoadingId] = useState<string>("");
  const toggleEgress = async (r: DockerContainerItem, enabled: boolean) => {
    setEgressLoadingId(r.id);
    try {
      const status = await setDockerContainerEgress(r.id, enabled);
      setRows((prev) =>
        prev.map((item) =>
          item.id === r.id ? { ...item, egress_blocked: status.enabled } : item,
        ),
      );
      message.success(
        status.message ||
          (status.enabled ? "已禁止主动出站" : "已恢复主动出站"),
      );
    } catch (err) {
      message.error(reportError(err, "设置出站隔离失败"));
    } finally {
      setEgressLoadingId("");
    }
  };
  return { egressLoadingId, toggleEgress };
}
