/** 容器写操作的目标引擎选择：只列本机存在、当前用户可连且未受限的引擎。
 *
 * 容器列表可跨引擎聚合查看，但创建容器 / 导入镜像必须落到一个明确的引擎，
 * 否则镜像会载入到默认 Docker 而用户以为进了普通用户的 Podman。留空表示
 * 继续使用系统设置里的默认引擎。
 */
import { useEffect, useState } from "react";
import { Select } from "antd";
import { getContainerEngine } from "@/api/container_engine";
import type { EngineCandidate } from "@/types/manager/settings/container_engine";

interface Props {
  /** 弹窗打开时刷新候选；省略按挂载时加载一次 */
  open?: boolean;
  value?: string;
  onChange?: (endpoint: string | undefined) => void;
  disabled?: boolean;
  placeholder?: string;
}

export default function EngineTargetSelect({
  value,
  onChange,
  disabled,
  placeholder = "当前默认引擎",
  open,
}: Props) {
  const [engines, setEngines] = useState<EngineCandidate[]>([]);

  useEffect(() => {
    if (open === false) {
      return;
    }
    let cancelled = false;
    getContainerEngine()
      .then((overview) => {
        if (!cancelled) {
          setEngines(
            overview.engines.filter(
              (e) => e.exists && e.accessible && !e.restricted_reason,
            ),
          );
        }
      })
      .catch(() => {
        // 候选加载失败不阻断表单：留空仍可走默认引擎。
      });
    return () => {
      cancelled = true;
    };
  }, [open]);

  return (
    <Select
      value={value}
      onChange={(next: string | undefined) => onChange?.(next)}
      disabled={disabled}
      allowClear
      showSearch={{ optionFilterProp: "label" }}
      placeholder={placeholder}
      options={engines.map((engine) => ({
        value: engine.endpoint,
        label: `${engine.label} · ${engine.endpoint}`,
      }))}
    />
  );
}
