/** 镜像仓库连接参数表单（新增 / 编辑共用）。 */
import { Form, Input, Radio, Switch, Typography } from "antd";
import type { DockerRegistryInput } from "@/types/container/registry";
import EngineBindSelect from "./EngineBindSelect";

export interface FormValues {
  name: string;
  url: string;
  protocol: "https" | "http";
  auth: boolean;
  username?: string;
  password?: string;
  engines?: string[];
}

interface Props {
  auth: boolean;
  editing: boolean;
  passwordRequired: boolean;
}

/** 表单值转接口入参（连接测试与保存共用）。 */
export function toRegistryInput(values: FormValues): DockerRegistryInput {
  return {
    name: values.name?.trim() || "",
    url: values.url?.trim() || "",
    protocol: values.protocol,
    auth: values.auth,
    username: values.auth ? values.username?.trim() || "" : "",
    password: values.password || "",
    engines: values.engines ?? [],
  };
}

export default function RegistryFormFields({
  auth,
  editing,
  passwordRequired,
}: Props) {
  return (
    <>
      <Form.Item
        name="name"
        label="名称"
        rules={[{ required: true, message: "请输入名称" }]}
      >
        <Input maxLength={100} placeholder="如：内网 Harbor" />
      </Form.Item>
      <Form.Item
        name="url"
        label="仓库地址"
        rules={[
          { required: true, message: "请输入仓库地址" },
          {
            pattern: /^[a-zA-Z0-9.[\]:-]+$/,
            message: "只填 host[:port]，不含路径、账号与协议前缀",
          },
        ]}
        extra={
          <Typography.Text type="secondary">
            拉取时镜像名形如{" "}
            <Typography.Text code>{`<地址>/nginx`}</Typography.Text>
          </Typography.Text>
        }
      >
        <Input maxLength={255} placeholder="registry.example.com:5000" />
      </Form.Item>
      <Form.Item
        name="engines"
        label="绑定引擎"
        extra="凭据只对绑定的引擎生效；不选表示仅默认引擎。可绑定多个 Docker 兼容引擎"
      >
        <EngineBindSelect />
      </Form.Item>
      <Form.Item name="protocol" label="协议">
        <Radio.Group
          options={[
            { value: "https", label: "HTTPS（默认）" },
            { value: "http", label: "HTTP" },
          ]}
        />
      </Form.Item>
      <Form.Item
        name="auth"
        label="需要认证"
        valuePropName="checked"
        extra="私有仓库开启，凭据加密落库；匿名仓库（如镜像加速代理）保持关闭"
      >
        <Switch />
      </Form.Item>
      {auth && (
        <>
          <Form.Item
            name="username"
            label="用户名"
            rules={[{ required: true, message: "请输入用户名" }]}
            extra="CNB 制品库固定填 cnb；其它仓库填实际用户名"
          >
            <Input maxLength={100} autoComplete="off" />
          </Form.Item>
          <Form.Item
            name="password"
            label="密码"
            rules={[
              {
                required: passwordRequired,
                message: "启用认证的新仓库必须填写密码或访问令牌",
              },
            ]}
            extra={
              editing
                ? "CNB 等制品库请填访问令牌；留空表示保持原密码不变"
                : "CNB 等制品库请填访问令牌（Token），不是登录密码"
            }
          >
            <Input.Password
              maxLength={100}
              autoComplete="new-password"
              placeholder={editing ? "留空保持不变" : "请输入密码"}
            />
          </Form.Item>
        </>
      )}
    </>
  );
}
