/** 镜像仓库的绑定引擎多选：值为 endpoint，空值表示仅默认引擎。 */
import { Select } from "antd";
import { useDockerCompatibleEngines } from "./useDockerCompatibleEngines";

interface Props {
  value?: string[];
  onChange?: (value: string[]) => void;
  disabled?: boolean;
}

export default function EngineBindSelect({ value, onChange, disabled }: Props) {
  const { engines } = useDockerCompatibleEngines();
  return (
    <Select
      mode="multiple"
      value={value ?? []}
      onChange={(next: string[]) => onChange?.(next)}
      disabled={disabled}
      allowClear
      showSearch={{ optionFilterProp: "label" }}
      placeholder="不绑定（仅默认引擎）"
      options={engines.map((engine) => ({
        value: engine.endpoint,
        label: `${engine.label} · ${engine.endpoint}`,
      }))}
    />
  );
}
