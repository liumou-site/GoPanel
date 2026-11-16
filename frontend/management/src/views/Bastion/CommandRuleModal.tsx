/**
 * 敏感命令规则 新增/编辑弹窗
 *
 * 匹配方式两种：子串（默认，`rm -rf` 能命中 `sudo rm -rf /tmp/x`）
 * 与正则（大小写变体等场景）。正则在保存前由后端校验可编译。
 */
import { useEffect } from "react";
import { Form, Input, Modal, Radio, Switch } from "antd";
import type { BastionCommandRule } from "@/types/bastion/response";

export type CommandRuleFormValues = {
  /** 命令或正则 */
  cmd: string;
  /** 匹配方式 */
  match: "contains" | "regex";
  /** 备注 */
  remark: string;
  /** 是否启用 */
  enable: boolean;
};

export default function CommandRuleModal({
  open,
  record,
  onCancel,
  onSubmit,
}: {
  /** 是否打开 */
  open: boolean;
  /** 编辑对象（null 表示新增） */
  record: BastionCommandRule | null;
  /** 关闭 */
  onCancel: () => void;
  /** 提交 */
  onSubmit: (values: CommandRuleFormValues) => void;
}) {
  const [form] = Form.useForm<CommandRuleFormValues>();

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue({
      cmd: record?.cmd || "",
      match: record?.match || "contains",
      remark: record?.remark || "",
      enable: record ? record.enable : true,
    });
  }, [open, record, form]);

  return (
    <Modal
      open={open}
      title={record ? "编辑敏感命令规则" : "新增敏感命令规则"}
      okText="保存"
      cancelText="取消"
      onCancel={onCancel}
      onOk={() => form.submit()}
      destroyOnHidden
    >
      <Form form={form} layout="vertical" onFinish={onSubmit}>
        <Form.Item
          name="cmd"
          label="命令 / 正则"
          rules={[{ required: true, message: "请输入命令或正则表达式" }]}
          extra="子串匹配区分大小写；需要覆盖变体请改用正则"
        >
          <Input
            placeholder="例如 rm -rf 或 (?i)drop\s+database"
            maxLength={255}
          />
        </Form.Item>
        <Form.Item name="match" label="匹配方式" initialValue="contains">
          <Radio.Group
            options={[
              { label: "子串包含", value: "contains" },
              { label: "正则表达式", value: "regex" },
            ]}
          />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input
            placeholder="为什么禁这条命令（便于事后复核）"
            maxLength={255}
          />
        </Form.Item>
        <Form.Item
          name="enable"
          label="启用"
          valuePropName="checked"
          extra="变更对下一次建立的会话生效，进行中的会话沿用旧规则表"
        >
          <Switch />
        </Form.Item>
      </Form>
    </Modal>
  );
}
