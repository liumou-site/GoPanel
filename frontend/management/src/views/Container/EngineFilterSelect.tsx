/** 列表页引擎筛选：容器 / 镜像 / 网络 / 卷共用，避免各页重复内联 Select。 */
import { Select } from "antd";
import { useEngineFilterOptions } from "./engineFilterOptions";

interface Props {
  value?: string;
  onChange?: (value: string) => void;
  disabled?: boolean;
  placeholder?: string;
}

export default function EngineFilterSelect({
  value,
  onChange,
  disabled,
  placeholder = "全部引擎",
}: Props) {
  const options = useEngineFilterOptions();
  return (
    <Select
      value={value ?? ""}
      onChange={onChange}
      disabled={disabled}
      options={options}
      placeholder={placeholder}
      style={{ width: 132 }}
    />
  );
}
