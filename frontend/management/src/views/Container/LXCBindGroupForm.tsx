/** 绑定组表单字段；由弹窗和嵌套弹窗内的行内卡片复用。 */
import { Input, Space } from "antd";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { LXCBindGroupEditor } from "./LXCBindGroupEditor";

export type LXCBindGroupDraft = {
  id?: number;
  name: string;
  description: string;
  binds: LXCBindMount[];
};

export const emptyLXCBindGroupDraft = (): LXCBindGroupDraft => ({
  name: "",
  description: "",
  binds: [],
});

export function LXCBindGroupForm({
  draft,
  saving,
  onChange,
}: {
  draft: LXCBindGroupDraft;
  saving: boolean;
  onChange: (draft: LXCBindGroupDraft) => void;
}) {
  return (
    <Space direction="vertical" size={10} style={{ width: "100%" }}>
      <Input
        placeholder="绑定组名称，如 cache-binds"
        value={draft.name}
        maxLength={64}
        onChange={(e) => onChange({ ...draft, name: e.target.value })}
      />
      <Input.TextArea
        placeholder="描述（可选），说明这套绑定适用于哪些场景"
        value={draft.description}
        maxLength={255}
        rows={2}
        onChange={(e) => onChange({ ...draft, description: e.target.value })}
      />
      <LXCBindGroupEditor
        binds={draft.binds}
        disabled={saving}
        onChange={(binds) => onChange({ ...draft, binds })}
      />
    </Space>
  );
}
