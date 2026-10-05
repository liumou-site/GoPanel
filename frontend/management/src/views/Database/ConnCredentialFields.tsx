/** 凭据与连接选项字段块：初始库 / 账号 / 密码 / 超时 / TLS / systemd 服务（自 InstanceFormModal 拆分） */
import { Checkbox, Form, Input, InputNumber, Space } from "antd";

interface Props {
  /** 编辑态：管理密码留空表示沿用原密码 */
  editing: boolean;
}

export default function ConnCredentialFields({ editing }: Props) {
  return (
    <>
      <Space size={16} style={{ display: "flex" }} wrap>
        <Form.Item
          name="initial_db"
          label="初始库"
          style={{ width: 200 }}
          extra="PG 默认 postgres，MongoDB 默认 admin"
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="username"
          label="管理账号"
          rules={[{ required: true, message: "请输入账号" }]}
          style={{ width: 200 }}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="password"
          label={editing ? "管理密码（留空沿用）" : "管理密码"}
          rules={[
            ({ getFieldValue }) => ({
              validator: (_, value) =>
                !value && getFieldValue("from") === "remote" && !editing
                  ? Promise.reject(new Error("请输入密码"))
                  : Promise.resolve(),
            }),
          ]}
          style={{ width: 200 }}
          extra="宿主机/容器免密部署可留空"
        >
          <Input.Password />
        </Form.Item>
        <Form.Item name="timeout" label="超时(秒)" style={{ width: 120 }}>
          <InputNumber min={1} max={300} style={{ width: "100%" }} />
        </Form.Item>
      </Space>
      <Space size={16}>
        <Form.Item name="ssl" valuePropName="checked">
          <Checkbox>启用 TLS</Checkbox>
        </Form.Item>
        <Form.Item name="skip_verify" valuePropName="checked">
          <Checkbox>跳过证书校验</Checkbox>
        </Form.Item>
      </Space>
      <Form.Item noStyle shouldUpdate>
        {({ getFieldValue }) =>
          getFieldValue("from") === "host" ? (
            <Form.Item
              name="service_unit"
              label="systemd 服务"
              style={{ width: 300 }}
              extra="如 mariadb.service / redis-server.service，用于启停与重载（可空）"
            >
              <Input placeholder="自动填写常可留空" />
            </Form.Item>
          ) : null
        }
      </Form.Item>
    </>
  );
}
