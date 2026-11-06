/**
 * 受管主机新增/编辑表单
 *
 * 支持两种凭据：密码 / 私钥（可带口令）；私钥可从本机 ~/.ssh 直接选用
 * （适配面板所在机器已做好免密登录的场景），也可手动粘贴。
 * - 记住凭据（默认）：凭据加密托管，编辑时留空表示沿用原值，面板不回显；
 * - 不记住凭据：不保存任何凭据，用户在每次连接时临时输入；
 *   此时表单中填写的凭据仅用于「检测」按钮的保存前实测，不会落库。
 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Select,
  Switch,
  message,
} from "antd";
import { ApiOutlined } from "@ant-design/icons";
import { checkBastionHostForm } from "@/api/bastion";
import type { BastionHost } from "@/types/bastion/response";
import type { BastionHostFormData } from "@/types/bastion/request";
import type { BastionGroup } from "@/types/bastion/response";
import { reportError } from "@/utils/error";
import { equalsCI } from "@/utils/strEq";
import HostFormFields from "./HostFormFields";
import "./bastion.css";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
  record?: BastionHost | null; /** 编辑时的主机记录（可选，新增时为 null） */
  groups: BastionGroup[]; /** 可选分组列表（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    data: BastionHostFormData,
  ) => Promise<void>; /** 提交表单回调（必填） */
}

const EMPTY: BastionHostFormData = {
  name: "",
  host: "",
  port: 22,
  username: "root",
  auth_type: "password",
  remember_credential: true,
  password: "",
  private_key: "",
  passphrase: "",
  group_uuid: "",
  remark: "",
  local_key_name: "",
  local_key_user: "",
};

export default function HostForm({
  open,
  isEdit,
  record,
  groups,
  onCancel,
  onSubmit,
}: Props) {
  const [form] = Form.useForm<BastionHostFormData>();
  const [checking, setChecking] = useState(false);
  const authType = Form.useWatch("auth_type", form) || "password";
  const remember = Form.useWatch("remember_credential", form);
  const rememberOn = remember !== false; // 未初始化时按 true 处理

  useEffect(() => {
    if (!open) {
      return;
    }
    if (record) {
      form.setFieldsValue({
        name: record.name,
        host: record.host,
        port: record.port,
        username: record.username,
        auth_type: record.auth_type,
        remember_credential: record.remember_credential !== false,
        group_uuid: record.group_uuid || "",
        remark: record.remark || "",
        password: "",
        private_key: "",
        passphrase: "",
        local_key_name: "",
        local_key_user: "",
      });
    } else {
      form.setFieldsValue(EMPTY);
    }
  }, [open, record, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    await onSubmit(values);
  };

  /** 保存前实测连通性：新增用表单凭据；编辑凭据留空时回退已托管凭据（后端按 uuid 判定） */
  const handleCheck = async () => {
    let values: BastionHostFormData;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setChecking(true);
    try {
      const res = await checkBastionHostForm({
        ...values,
        uuid: isEdit && record?.uuid ? record.uuid : undefined,
      });
      if (equalsCI(res.status, "online")) {
        message.success(`连接成功：${res.message}`);
      } else {
        message.warning(`连接失败：${res.message}`);
      }
    } catch (err) {
      message.error(reportError(err, "检测失败"));
    } finally {
      setChecking(false);
    }
  };

  return (
    <Modal
      title={isEdit ? "编辑主机" : "新增主机"}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      width={620}
      destroyOnClose
      footer={[
        <Button
          key="check"
          icon={<ApiOutlined />}
          loading={checking}
          onClick={handleCheck}
        >
          检测
        </Button>,
        <Button key="cancel" onClick={onCancel}>
          取消
        </Button>,
        <Button key="ok" type="primary" onClick={handleOk}>
          确定
        </Button>,
      ]}
    >
      {rememberOn ? (
        <Alert
          className="bastion-form-alert"
          type="info"
          showIcon
          message="凭据将加密存储，接口不回传明文；编辑时留空表示不修改。"
        />
      ) : (
        <Alert
          className="bastion-form-alert"
          type="warning"
          showIcon
          message="不保存凭据：每次连接时需要手动输入。此处填写的内容仅用于「检测」，不会保存。"
        />
      )}
      <Form form={form} layout="vertical" style={{ marginTop: 12 }}>
        <Form.Item
          label="主机名称"
          name="name"
          rules={[{ required: true, message: "请输入主机名称" }]}
        >
          <Input placeholder="如：web-01" />
        </Form.Item>
        <Form.Item
          label="主机地址"
          name="host"
          rules={[{ required: true, message: "请输入主机地址" }]}
        >
          <Input placeholder="IP 或域名，如 10.0.0.1" />
        </Form.Item>
        <Form.Item
          label="SSH 端口"
          name="port"
          rules={[{ required: true, message: "请输入端口" }]}
        >
          <InputNumber min={1} max={65535} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item
          label="登录用户"
          name="username"
          rules={[{ required: true, message: "请输入登录用户" }]}
        >
          <Input placeholder="如：root" />
        </Form.Item>
        <Form.Item label="认证方式" name="auth_type">
          <Radio.Group>
            <Radio.Button value="password">密码</Radio.Button>
            <Radio.Button value="key">密钥（私钥）</Radio.Button>
          </Radio.Group>
        </Form.Item>
        <Form.Item
          label="记住登录凭据"
          name="remember_credential"
          valuePropName="checked"
          tooltip="关闭后凭据不会保存，连接时再输入"
        >
          <Switch checkedChildren="记住" unCheckedChildren="不保存" />
        </Form.Item>
        <HostFormFields
          authType={authType}
          rememberOn={rememberOn}
          isEdit={isEdit}
        />
        <Form.Item label="分组" name="group_uuid">
          <Select
            allowClear
            showSearch
            placeholder="可选，用于归类"
            options={groups.map((g) => ({ value: g.uuid, label: g.name }))}
          />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
