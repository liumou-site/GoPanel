/** 凭据与连接选项字段块：按数据库类型渲染对应字段（自 InstanceFormModal 拆分） */
import { Checkbox, Form, Input, InputNumber, Space } from "antd";
import { fieldSpecOf } from "./instanceFormShared";

interface Props {
  /** 编辑态：管理密码留空表示沿用原密码 */
  editing: boolean;
}

export default function ConnCredentialFields({ editing }: Props) {
  return (
    <>
      {/* 订阅类型变化：缓存类无账号、无初始库，也不支持面板侧 TLS 配置 */}
      <Form.Item noStyle shouldUpdate>
        {({ getFieldValue }) => {
          const spec = fieldSpecOf(getFieldValue("type"));
          return (
            <>
              <Space size={16} style={{ display: "flex" }} wrap>
                {spec.initialDB.visible && (
                  <Form.Item
                    name="initial_db"
                    label={spec.initialDB.label}
                    style={{ width: 200 }}
                    extra={spec.initialDB.extra || undefined}
                    preserve={false}
                  >
                    <Input />
                  </Form.Item>
                )}
                {spec.username.visible && (
                  <Form.Item
                    name="username"
                    label={spec.username.label}
                    rules={
                      spec.username.required
                        ? [{ required: true, message: "请输入账号" }]
                        : []
                    }
                    style={{ width: 200 }}
                    extra={spec.username.extra || undefined}
                    preserve={false}
                  >
                    <Input />
                  </Form.Item>
                )}
                <Form.Item
                  name="password"
                  label={
                    editing
                      ? `${spec.password.label}（留空沿用）`
                      : spec.password.label
                  }
                  rules={[
                    ({ getFieldValue: get }) => ({
                      validator: (_, value) =>
                        !value &&
                        get("from") === "remote" &&
                        !editing &&
                        spec.password.requiredForRemote
                          ? Promise.reject(new Error("请输入密码"))
                          : Promise.resolve(),
                    }),
                  ]}
                  style={{ width: 200 }}
                  extra={spec.password.extra}
                >
                  <Input.Password />
                </Form.Item>
                <Form.Item
                  name="timeout"
                  label="超时(秒)"
                  style={{ width: 120 }}
                >
                  <InputNumber min={1} max={300} style={{ width: "100%" }} />
                </Form.Item>
              </Space>
              {spec.tls.visible && (
                <Space size={16}>
                  <Form.Item
                    name="ssl"
                    valuePropName="checked"
                    preserve={false}
                  >
                    <Checkbox>启用 TLS</Checkbox>
                  </Form.Item>
                  <Form.Item
                    name="skip_verify"
                    valuePropName="checked"
                    preserve={false}
                  >
                    <Checkbox>跳过证书校验</Checkbox>
                  </Form.Item>
                </Space>
              )}
            </>
          );
        }}
      </Form.Item>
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
