/** 网络 / 卷 / 编排页签的引擎口径提示。
 *
 * 这三类资源接口仍按「当前默认引擎」读取（与删除、清理等写操作保持一致），
 * 而容器与镜像列表是跨引擎聚合的。把默认引擎显式标出来，避免用户以为在
 * 用户态 Podman 中看到的网络/卷会在默认 Docker 里也出现。
 */
import { useEffect, useState } from "react";
import { Alert } from "antd";
import { getContainerEngine } from "@/api/container_engine";

export default function EngineScopeTip({
  resources = "网络、卷",
}: {
  /** 当前受默认引擎约束的资源类别（用于提示文案）。 */
  resources?: string;
}) {
  const [text, setText] = useState("");

  useEffect(() => {
    let cancelled = false;
    getContainerEngine()
      .then((overview) => {
        if (cancelled) {
          return;
        }
        if (overview.requires_choice) {
          setText(
            "检测到多个容器引擎且尚未选择默认引擎：请先在「引擎」Tab 中选择，否则镜像/网络/卷列表不可用。",
          );
          return;
        }
        const active = overview.engines.find(
          (e) => e.endpoint === overview.endpoint,
        );
        const label = active?.label || overview.kind.toUpperCase();
        setText(
          `${resources}列表仅展示当前默认引擎（${label}）；普通用户 Podman/Kiri/nerdctl 的资源请在创建容器或上传镜像时选择对应目标引擎。`,
        );
      })
      .catch(() => {
        // 提示失败不影响列表本身。
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (!text) {
    return null;
  }
  return (
    <Alert
      type="info"
      showIcon
      className="docker-engine-scope-tip"
      message={text}
    />
  );
}
