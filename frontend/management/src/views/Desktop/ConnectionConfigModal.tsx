/**
 * 远程桌面连接参数弹窗：采集地址 / guacd 地址 / 自动拉起开关 / VNC 口令。
 *
 * 端口不写死：5900 被系统远程桌面（x0vncserver 等）占用时改成 5901，
 * 保存后写入 config.toml 的 [desktop] 段并热应用。
 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  Modal,
  Space,
  Switch,
  Tooltip,
  message,
} from "antd";
import { RedoOutlined } from "@ant-design/icons";
import {
  getDesktopConfig,
  saveDesktopConfig,
  resetDesktopVncPassword,
} from "@/api/desktop";
import type {
  DesktopConfig,
  DesktopConfigUpdate,
} from "@/types/desktop/response";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  onClose: () => void;
  /** 保存成功后刷新页面自检 */
  onSaved: () => void;
}

export default function ConnectionConfigModal({
  open,
  onClose,
  onSaved,
}: Props) {
  const [form] = Form.useForm<DesktopConfigUpdate>();
  const [passwordSet, setPasswordSet] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setLoading(true);
    getDesktopConfig()
      .then((cfg: DesktopConfig) => {
        setPasswordSet(cfg.vnc_password_set);
        form.setFieldsValue({
          enabled: cfg.enabled,
          display: cfg.display,
          vnc_addr: cfg.vnc_addr,
          vnc_addr_for_guacd: cfg.vnc_addr_for_guacd,
          guacd_addr: cfg.guacd_addr,
          auto_start_vnc: cfg.auto_start_vnc,
          vnc_password: "",
        });
      })
      .catch((e) => message.error(reportError(e, "读取连接参数失败")))
      .finally(() => setLoading(false));
  }, [open, form]);

  const submit = async () => {
    let values: DesktopConfigUpdate;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      await saveDesktopConfig({
        ...values,
        vnc_password: values.vnc_password?.trim() || undefined,
      });
      message.success("连接参数已保存并生效");
      onSaved();
      onClose();
    } catch (e) {
      message.error(reportError(e, "保存连接参数失败"));
    } finally {
      setSaving(false);
    }
  };

  const handleResetPassword = async () => {
    setResetting(true);
    try {
      await resetDesktopVncPassword();
      setPasswordSet(false);
      form.setFieldsValue({ vnc_password: "" });
      message.success("VNC 口令已重置为随机值");
      onSaved();
    } catch (e) {
      message.error(reportError(e, "重置 VNC 口令失败"));
    } finally {
      setResetting(false);
    }
  };

  return (
    <Modal
      open={open}
      title="连接参数"
      width={560}
      okText="保存并生效"
      onCancel={onClose}
      onOk={() => void submit()}
      confirmLoading={saving}
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title="端口被占用时可以改采集地址"
        description="5900 被系统远程桌面（如 x0vncserver）占用时，改成 127.0.0.1:5901 即可；保存后会回收旧 x11vnc，下次连接按新端口拉起。guacd 在桥接容器里时，再填「guacd 视角采集地址」。"
      />
      <Form form={form} layout="vertical" disabled={loading}>
        <Form.Item label="启用远程桌面" name="enabled" valuePropName="checked">
          <Switch />
        </Form.Item>
        <Form.Item
          label="X11 显示号"
          name="display"
          rules={[
            { required: true, message: "请填写显示号" },
            { pattern: /^:\d+$/, message: "格式如 :0" },
          ]}
        >
          <Input placeholder=":0" />
        </Form.Item>
        <Form.Item
          label="采集地址（面板视角）"
          name="vnc_addr"
          rules={[{ required: true, message: "请填写采集地址" }]}
          extra="本机 host:port；被系统 VNC 占用时改用 5901 等空闲端口"
        >
          <Input placeholder="127.0.0.1:5900" />
        </Form.Item>
        <Form.Item
          label="自动拉起 x11vnc"
          name="auto_start_vnc"
          valuePropName="checked"
          extra="未监听时由面板按需拉起；已在监听则直接复用"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          label="guacd 地址"
          name="guacd_addr"
          rules={[{ required: true, message: "请填写 guacd 地址" }]}
        >
          <Input placeholder="127.0.0.1:4822" />
        </Form.Item>
        <Form.Item
          label="guacd 视角采集地址（可选）"
          name="vnc_addr_for_guacd"
          extra="guacd 在桥接容器里时填容器可达的宿主地址，如 172.17.0.1:5901；host 网络留空"
        >
          <Input placeholder="留空沿用采集地址" />
        </Form.Item>
        <Form.Item
          label={
            passwordSet ? "VNC 口令（已设置，留空不修改）" : "VNC 口令（可选）"
          }
          name="vnc_password"
          extra="面板自己拉起的 x11vnc 使用随机口令；复用外部 VNC 时需填对应口令"
        >
          <Space.Compact style={{ width: "100%" }}>
            <Input.Password
              placeholder={
                passwordSet ? "留空保持原口令" : "留空则使用随机口令"
              }
              autoComplete="new-password"
            />
            <Tooltip title="重置为随机口令并重启 x11vnc">
              <Button
                icon={<RedoOutlined />}
                loading={resetting}
                onClick={() => void handleResetPassword()}
              >
                重置
              </Button>
            </Tooltip>
          </Space.Compact>
        </Form.Item>
      </Form>
    </Modal>
  );
}
