/** 主机清单导入选项表单：解析格式 / 统一凭据 / 分组策略 / 覆盖选项 */

import { Checkbox, Form, Input, Radio, Select } from "antd";
import type { FormInstance } from "antd";
import type {
  BastionImportFormat,
  BastionImportGroupMode,
} from "@/types/bastion/response";
import type { BastionGroup } from "@/types/bastion/response";

/** 导入选项表单值（含全部可选字段，便于统一重置） */
export interface ImportOptionsFormValues {
  format: BastionImportFormat; /** 导入文件解析格式 */
  group_mode: BastionImportGroupMode; /** 分组策略 */
  group: string; /** 统一归入的分组名 */
  username: string; /** 统一登录用户名 */
  auth_type: "" | "password" | "key"; /** 统一认证方式（空=不提供） */
  password: string; /** 统一登录密码 */
  private_key: string; /** 统一私钥内容 */
  passphrase: string; /** 私钥口令 */
  remark: string; /** 统一备注 */
  overwrite: boolean; /** 同名主机是否覆盖更新 */
}

/** 表单初始值（新增导入时使用） */
export const EMPTY_FORM: ImportOptionsFormValues = {
  format: "auto",
  group_mode: "keep",
  group: "",
  username: "",
  auth_type: "",
  password: "",
  private_key: "",
  passphrase: "",
  remark: "",
  overwrite: false,
};

interface ImportOptionsFormProps {
  form: FormInstance<ImportOptionsFormValues>; /** 父组件传入的表单实例（必填） */
  groups: BastionGroup[]; /** 可选分组列表（必填） */
  authType:
    "" | "password" | "key" | undefined; /** 当前选中的认证方式（必填） */
  groupMode:
    BastionImportGroupMode | undefined; /** 当前选中的分组策略（必填） */
}

export default function ImportOptionsForm({
  form,
  groups,
  authType,
  groupMode,
}: ImportOptionsFormProps) {
  return (
    <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
      <Form.Item
        label="解析格式"
        name="format"
        tooltip="自动识别会按内容判断 ssh_config 或逐行清单"
      >
        <Select
          options={[
            { value: "auto", label: "自动识别" },
            { value: "ssh_config", label: "SSH 配置（~/.ssh/config）" },
            { value: "inventory", label: "主机清单（每行一台）" },
          ]}
        />
      </Form.Item>
      <Form.Item
        label="登录用户"
        name="username"
        tooltip="留空则沿用清单中的用户"
      >
        <Input placeholder="可选，如 root" />
      </Form.Item>
      <Form.Item
        label="统一凭据"
        name="auth_type"
        tooltip="清单通常不含凭据，可在此统一提供"
      >
        <Radio.Group>
          <Radio.Button value="">不提供</Radio.Button>
          <Radio.Button value="password">密码</Radio.Button>
          <Radio.Button value="key">密钥</Radio.Button>
        </Radio.Group>
      </Form.Item>
      {authType === "password" && (
        <Form.Item label="登录密码" name="password">
          <Input.Password placeholder="统一密码" />
        </Form.Item>
      )}
      {authType === "key" && (
        <>
          <Form.Item label="私钥内容" name="private_key">
            <Input.TextArea
              rows={4}
              placeholder="-----BEGIN OPENSSH PRIVATE KEY----- ..."
            />
          </Form.Item>
          <Form.Item label="私钥口令" name="passphrase">
            <Input.Password placeholder="可选" />
          </Form.Item>
        </>
      )}
      <Form.Item label="分组策略" name="group_mode">
        <Select
          options={[
            { value: "keep", label: "沿用清单中的分组" },
            { value: "overwrite", label: "统一归入指定分组" },
            { value: "ignore", label: "不设置分组" },
          ]}
        />
      </Form.Item>
      {groupMode === "overwrite" && (
        <Form.Item label="归入分组" name="group">
          <Select
            allowClear
            showSearch
            mode="tags"
            maxCount={1}
            placeholder="输入或选择分组"
            options={groups.map((g) => ({ value: g.name, label: g.name }))}
          />
        </Form.Item>
      )}
      <Form.Item label="统一备注" name="remark">
        <Input placeholder="可选，覆盖清单中的备注" />
      </Form.Item>
      <Form.Item name="overwrite" valuePropName="checked">
        <Checkbox>同名主机覆盖更新（默认跳过，不修改已有主机）</Checkbox>
      </Form.Item>
    </Form>
  );
}
