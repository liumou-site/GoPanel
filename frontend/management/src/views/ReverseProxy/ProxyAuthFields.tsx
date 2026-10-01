/**
 * 站点授权访问设置区块（HTTP Basic Auth）
 *
 * 开启后可维护多个用户名 / 密码行：密码留空表示沿用原密码（服务端合并），
 * TCP/UDP 四层代理不适用本区块（由父组件按站点类型条件渲染）。
 */
import { Button, Form, Input, Space, Switch, Typography } from "antd";
import type { FormInstance } from "antd";
import { MinusCircleOutlined, PlusOutlined } from "@ant-design/icons";

interface ProxyAuthFieldsProps {
  form: FormInstance; /** 父组件传入的表单实例（必填，读写 auth_* 字段） */
}

export default function ProxyAuthFields({ form }: ProxyAuthFieldsProps) {
  return (
    <>
      <Form.Item
        noStyle
        shouldUpdate={(p, c) => p.auth_enabled !== c.auth_enabled}
      >
        {({ getFieldValue }) => (
          <Form.Item label="授权访问" style={{ marginBottom: 8 }}>
            <Switch
              checked={getFieldValue("auth_enabled") === "on"}
              onChange={(checked) =>
                form.setFieldsValue({ auth_enabled: checked ? "on" : "off" })
              }
              checkedChildren="开启"
              unCheckedChildren="关闭"
            />
            <Typography.Text type="secondary" style={{ marginLeft: 8 }}>
              开启后访问站点需输入用户名密码（HTTP Basic Auth）
            </Typography.Text>
          </Form.Item>
        )}
      </Form.Item>
      <Form.Item
        noStyle
        shouldUpdate={(p, c) => p.auth_enabled !== c.auth_enabled}
      >
        {({ getFieldValue }) =>
          getFieldValue("auth_enabled") === "on" ? (
            <>
              <Form.Item label="认证提示语" name="auth_realm">
                <Input placeholder="Authorized" style={{ width: 240 }} />
              </Form.Item>
              <Form.Item label="授权用户" style={{ marginBottom: 8 }} required>
                <Form.List name="auth_users">
                  {(fields, { add, remove }) => (
                    <>
                      {fields.map(({ key, name }) => (
                        <Space
                          key={key}
                          style={{ display: "flex", marginBottom: 4 }}
                          align="baseline"
                        >
                          <Form.Item
                            name={[name, "username"]}
                            noStyle
                            rules={[
                              { required: true, message: "请输入用户名" },
                            ]}
                          >
                            <Input
                              placeholder="用户名"
                              style={{ width: 160 }}
                            />
                          </Form.Item>
                          <Form.Item name={[name, "password"]} noStyle>
                            <Input.Password
                              placeholder="密码（编辑时留空保持原密码）"
                              style={{ width: 200 }}
                              autoComplete="new-password"
                            />
                          </Form.Item>
                          <MinusCircleOutlined onClick={() => remove(name)} />
                        </Space>
                      ))}
                      <Button
                        size="small"
                        icon={<PlusOutlined />}
                        onClick={() => add({ username: "", password: "" })}
                      >
                        添加用户
                      </Button>
                    </>
                  )}
                </Form.List>
              </Form.Item>
            </>
          ) : null
        }
      </Form.Item>
    </>
  );
}
