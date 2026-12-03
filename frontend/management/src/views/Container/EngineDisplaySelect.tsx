/** 引擎设置 — 「默认显示引擎」多选：空值表示全部，限制容器/镜像列表默认范围。 */
import { Form, Select } from "antd";
import { useMemo } from "react";
import type {
  ContainerEngineKind,
  EngineCandidate,
} from "@/types/manager/settings/container_engine";
import { ENGINE_LABELS, ENGINE_ORDER } from "./engineFilterOptions";

export default function EngineDisplaySelect({
  candidates,
  currentKind,
  visible = [],
}: {
  candidates: EngineCandidate[];
  currentKind?: ContainerEngineKind;
  visible?: ContainerEngineKind[];
}) {
  const options = useMemo(() => {
    const kinds = new Set<string>(
      candidates.map((candidate) => candidate.kind),
    );
    if (currentKind) kinds.add(currentKind);
    visible.forEach((kind) => kinds.add(kind));
    return ENGINE_ORDER.filter((kind) => kinds.has(kind)).map((kind) => ({
      value: kind,
      label: ENGINE_LABELS[kind],
    }));
  }, [candidates, currentKind, visible]);

  return (
    <Form.Item
      label="默认显示引擎"
      name="visible_engines"
      extra="留空表示全部（默认）；选择单个或多个引擎后，容器/镜像列表默认只展示这些引擎的数据。不影响默认执行引擎与单引擎操作。"
    >
      <Select
        mode="multiple"
        allowClear
        placeholder="全部引擎（默认）"
        options={options}
      />
    </Form.Item>
  );
}
