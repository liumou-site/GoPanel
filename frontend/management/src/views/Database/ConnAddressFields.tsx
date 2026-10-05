/** 连接地址输入块：socket 地址动态提示 + 端口按需必填（自 InstanceFormModal 拆分） */
import { Form, Input, InputNumber, Space } from "antd";

/** 地址以 / 开头视为 unix socket 连接（MySQL/MariaDB 免密纳管），端口不生效 */
function isSocketAddress(v: unknown): boolean {
  return String(v || "").startsWith("/");
}

export default function ConnAddressFields() {
  return (
    <Form.Item noStyle shouldUpdate>
      {({ getFieldValue }) => {
        const socket = isSocketAddress(getFieldValue("address"));
        return (
          <Space size={16} style={{ display: "flex" }} wrap>
            <Form.Item
              name="address"
              label="地址 / 容器名"
              rules={[{ required: true, message: "请输入地址" }]}
              style={{ width: 300 }}
              extra={
                socket
                  ? "以 / 开头按 Unix Socket 连接（MySQL/MariaDB 免密纳管），端口不生效"
                  : undefined
              }
            >
              <Input placeholder="IP/域名、容器名，或 socket 路径（以 / 开头）" />
            </Form.Item>
            <Form.Item
              name="port"
              label="端口"
              rules={[
                ({ getFieldValue: getAddr }) => ({
                  validator: (_, value) =>
                    !value && !isSocketAddress(getAddr("address"))
                      ? Promise.reject(new Error("请输入端口"))
                      : Promise.resolve(),
                }),
              ]}
              style={{ width: 120 }}
            >
              <InputNumber min={1} max={65535} style={{ width: "100%" }} />
            </Form.Item>
            <Form.Item name="version" label="版本" style={{ width: 140 }}>
              <Input placeholder="展示用，可空" />
            </Form.Item>
          </Space>
        );
      }}
    </Form.Item>
  );
}
