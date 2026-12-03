/** 镜像仓库状态标签：未识别的后端取值回退到“未检测”。 */
import { Tag, Tooltip } from "antd";
import type { RegistryStatusMeta } from "./registryMeta";

interface Props {
  meta?: RegistryStatusMeta;
  message?: string;
}

export default function RegistryStatusTag({ meta, message }: Props) {
  const current = meta || { color: "default", text: "未检测" };
  return (
    <Tooltip title={message || undefined}>
      <Tag color={current.color}>{current.text}</Tag>
    </Tooltip>
  );
}
