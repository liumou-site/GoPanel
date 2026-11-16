/**
 * 安全码防护设置面板
 *
 * - 未设置安全码时：输入并开启即可
 * - 已设置时：可开启/关闭（关闭需输入当前安全码），或修改安全码（需旧码 + 新码）
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from "antd";
import {
  getBastionSecurity,
  setBastionSecurity,
  toggleBastionSecurity,
} from "@/api/bastion";
import type { BastionSecurityState } from "@/types/bastion/response";
import { reportError } from "@/utils/error";

export default function SecurityPanel() {
  const [state, setState] = useState<BastionSecurityState | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);
  const [setOpen, setSetOpen] = useState(false);
  const [closeOpen, setCloseOpen] = useState(false);
  const [form] = Form.useForm<{ code: string; old_code?: string }>();
  const [closeForm] = Form.useForm<{ code: string }>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getBastionSecurity();
      setState(res);
    } catch (err) {
      message.error(reportError(err, "读取安全码状态失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  /** 开启防护：未设置安全码时需先设置 */
  const handleEnable = async (checked: boolean) => {
    if (!state) return;
    if (checked) {
      if (!state.has_code) {
        form.resetFields();
        setSetOpen(true);
        return;
      }
      setActing(true);
      try {
        await toggleBastionSecurity(true);
        message.success("已开启安全码防护");
        load();
      } catch (err) {
        message.error(reportError(err, "开启失败"));
      } finally {
        setActing(false);
      }
      return;
    }
    // 关闭需校验安全码
    closeForm.resetFields();
    setCloseOpen(true);
  };

  const submitSet = async () => {
    let values: { code: string; old_code?: string };
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setActing(true);
    try {
      await setBastionSecurity(values.code, {
        oldCode: values.old_code,
        enabled: true,
      });
      message.success("安全码已保存并开启防护");
      setSetOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "设置安全码失败"));
    } finally {
      setActing(false);
    }
  };

  const submitClose = async () => {
    let values: { code: string };
    try {
      values = await closeForm.validateFields();
    } catch {
      return;
    }
    setActing(true);
    try {
      await toggleBastionSecurity(false, values.code);
      message.success("已关闭安全码防护");
      setCloseOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "关闭失败"));
    } finally {
      setActing(false);
    }
  };

  const hasCode = !!state?.has_code;

  return (
    <Card size="small" loading={loading} className="bastion-stat-card">
      <Space orientation="vertical" size={8} style={{ width: "100%" }}>
        <Space>
          <Typography.Text strong>安全码防护</Typography.Text>
          <Tag color={state?.enabled ? "green" : "default"}>
            {state?.enabled ? "已开启" : "已关闭"}
          </Tag>
          {!hasCode && <Tag color="orange">尚未设置安全码</Tag>}
        </Space>
        <Typography.Text type="secondary">
          开启后，连接（检测）SSH
          主机前需校验安全码；关闭或修改安全码同样需要校验，
          防止会话被劫持后直接绕过防护。安全码仅保存摘要，无法找回，请妥善保管。
        </Typography.Text>
        <Space>
          <Switch
            checked={!!state?.enabled}
            loading={acting}
            onChange={handleEnable}
            checkedChildren="开启"
            unCheckedChildren="关闭"
          />
          <Button
            onClick={() => {
              form.resetFields();
              setSetOpen(true);
            }}
          >
            {hasCode ? "修改安全码" : "设置安全码"}
          </Button>
        </Space>
      </Space>

      {/* 设置 / 修改安全码 */}
      <Modal
        title={hasCode ? "修改安全码" : "设置安全码"}
        open={setOpen}
        onOk={submitSet}
        onCancel={() => setSetOpen(false)}
        confirmLoading={acting}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" style={{ marginTop: 12 }}>
          {hasCode && (
            <Form.Item
              label="当前安全码"
              name="old_code"
              rules={[{ required: true, message: "请输入当前安全码" }]}
            >
              <Input.Password placeholder="当前安全码" autoFocus />
            </Form.Item>
          )}
          <Form.Item
            label="新安全码"
            name="code"
            rules={[
              { required: true, message: "请输入安全码" },
              { min: 4, max: 64, message: "长度需为 4-64 位" },
            ]}
            tooltip="仅保存摘要，无法找回"
          >
            <Input.Password placeholder="4-64 位" autoFocus={!hasCode} />
          </Form.Item>
        </Form>
      </Modal>

      {/* 关闭防护（需校验安全码） */}
      <Modal
        title="关闭安全码防护"
        open={closeOpen}
        onOk={submitClose}
        onCancel={() => setCloseOpen(false)}
        confirmLoading={acting}
        okText="确认关闭"
        okButtonProps={{ danger: true }}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">
          关闭后连接主机将不再要求安全码，请确认已了解风险。
        </Typography.Paragraph>
        <Form form={closeForm} layout="vertical">
          <Form.Item
            label="安全码"
            name="code"
            rules={[{ required: true, message: "请输入安全码" }]}
          >
            <Input.Password placeholder="请输入当前安全码" autoFocus />
          </Form.Item>
        </Form>
        <Popconfirm title="确定关闭安全码防护？" onConfirm={submitClose}>
          <span style={{ display: "none" }} />
        </Popconfirm>
      </Modal>
    </Card>
  );
}
