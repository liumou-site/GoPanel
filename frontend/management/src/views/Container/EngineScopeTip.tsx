/** 网络 / 卷 / 编排页签的引擎口径提示。
 *
 * 网络、卷已按引擎聚合展示并支持切换；编排仍只作用于当前默认引擎，
 * 因此这里把默认引擎显式标出来，避免误以为编排会落到用户态 Podman。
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
          `${resources}列表按引擎聚合，默认展示设置中选中的可见引擎；当前默认引擎为 ${label}，创建 / 删除等操作请在列表的「归属」列确认目标引擎。`,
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
