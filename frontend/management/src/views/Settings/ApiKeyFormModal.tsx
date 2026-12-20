/** API Key 新建/编辑弹窗表单（自 ApiKeyTab 拆分；表单实例由页面传入，弹窗不自建 form） */
import {
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
  Typography,
} from "antd";
import type { FormInstance } from "antd";
import type {
  ApiKeyItem,
  ApiKeyPermission,
  ApiKeyScopeOption,
} from "@/types/manager/settings/apikey";
import ApiKeyPermissionEditor from "./ApiKeyPermissionEditor";

/** 弹窗表单字段 */
export interface ApiKeyFormValues {
  name: string;
  remark?: string;
  whitelist: string[];
  permissions: ApiKeyPermission[];
  enabled?: boolean;
  expiresDays?: number;
}

interface Props {
  /** 表单实例（页面创建并传入） */
  form: FormInstance<ApiKeyFormValues>;
  /** 弹窗是否打开 */
  open: boolean;
  /** 编辑中的 Key（null = 新建） */
  editing: ApiKeyItem | null;
  /** 提交中 */
  saving: boolean;
  /** 当前客户端 IP（白名单默认值提示） */
  clientIp: string;
  /** 可授予的业务资源目录 */
  catalog: ApiKeyScopeOption[];
  /** 关闭弹窗 */
  onCancel: () => void;
  /** 确认提交 */
  onOk: () => void;
}

export default function ApiKeyFormModal({
  form,
  open,
  editing,
  saving,
  clientIp,
  catalog,
  onCancel,
  onOk,
}: Props) {
  return (
    <Modal
      title={editing ? `编辑 Key：${editing.name}` : "新建 API Key"}
      open={open}
      onCancel={onCancel}
      onOk={onOk}
      confirmLoading={saving}
      width={760}
      destroyOnHidden
      okText={editing ? "保存" : "创建"}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="name"
          label="名称"
          rules={[{ required: true, message: "名称不能为空" }]}
        >
          <Input placeholder="用途说明，如：DDNS 更新脚本" />
        </Form.Item>
        <Form.Item
          name="permissions"
          label="业务权限（至少选择一项；仅能访问所选业务资源）"
          rules={[
            {
              validator: (_, value: ApiKeyPermission[]) =>
                value && value.length > 0
                  ? Promise.resolve()
                  : Promise.reject(new Error("至少选择一项业务权限")),
            },
          ]}
        >
          <ApiKeyPermissionEditor catalog={catalog} />
        </Form.Item>
        <Form.Item
          name="whitelist"
          label="IP 白名单（必填，支持 IP 或 CIDR 网段）"
          rules={[
            {
              required: true,
              message: "必须设置 IP 白名单（不允许不限制来源）",
            },
            {
              validator: (_, value: string[]) =>
                (value || []).every(
                  (item) =>
                    !/^(0\.0\.0\.0\/0|::\/0|0\.0\.0\.0|::)$/.test(item.trim()),
                )
                  ? Promise.resolve()
                  : Promise.reject(
                      new Error("不允许设置全部地址（0.0.0.0/0、::/0）"),
                    ),
            },
          ]}
        >
          <Select
            mode="tags"
            tokenSeparators={[",", " ", "，"]}
            placeholder={
              clientIp
                ? `回车确认，默认已填当前客户端 IP：${clientIp}`
                : "输入 IP 或 CIDR 后回车"
            }
            open={false}
          />
        </Form.Item>
        <Form.Item
          name="expiresDays"
          label="有效期（天，0 表示永不过期）"
          tooltip="到期后该 Key 自动失效；编辑时按保存后剩余天数重新计算"
        >
          <InputNumber min={0} max={3650} style={{ width: 180 }} />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input.TextArea rows={2} placeholder="可选" />
        </Form.Item>
        {editing ? (
          <Form.Item name="enabled" label="状态" valuePropName="checked">
            <Switch checkedChildren="启用" unCheckedChildren="停用" />
          </Form.Item>
        ) : null}
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          调用方式：请求头携带 X-API-Key: &lt;密钥&gt;，来源 IP
          必须在白名单内。Key 只具备所选业务权限，
          不能访问用户信息、系统设置、备份升级等管理能力，也不会超过创建人当前角色权限。
        </Typography.Text>
      </Form>
    </Modal>
  );
}
