/**
 * 体检问题配置弹窗：把「该配却没配」变成体检页内一步可解的表单。
 *
 * 按体检项的 config kind 渲染对应表单（表单实现见同目录两个子组件）：
 *  - journal：journald 日志上限（SystemMaxUse / SystemKeepFree），保存即写
 *    drop-in + 可选清理 + 重启 journald 生效；
 *  - docker_log：Docker 容器日志上限（daemon.json 的 log-opts），保存后需
 *    重启 Docker 生效（可一键安全重启）。
 *
 * 配置成功后回调 onDone 触发重新体检，让刚修好的项当场变绿。
 */

import { Modal } from "antd";
import type { SystemCheckItem } from "@/types/system/response";
import JournalConfigForm from "./JournalConfigForm";
import DockerLogConfigForm from "./DockerLogConfigForm";

interface Props {
  /** 当前要配置的体检项（null = 关闭） */
  item: SystemCheckItem | null;
  onClose: () => void;
  /** 配置生效后的回调（父组件触发重新体检） */
  onDone: () => void;
}

export default function CheckConfigModal({ item, onClose, onDone }: Props) {
  const kind = item?.config ?? "";
  return (
    <Modal
      title={item ? `配置：${item.title}` : ""}
      open={!!item}
      onCancel={onClose}
      footer={null}
      width={560}
      destroyOnHidden
      mask={{ closable: false }}
    >
      {kind === "journal" ? (
        <JournalConfigForm onDone={onDone} onCancel={onClose} />
      ) : kind === "docker_log" ? (
        <DockerLogConfigForm onDone={onDone} onCancel={onClose} />
      ) : null}
    </Modal>
  );
}
