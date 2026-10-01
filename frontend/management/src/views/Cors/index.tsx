/**
 * 跨域(CORS)设置
 * 生效优先级：管理后台覆盖 > 启动配置（命令行/环境变量/config.yaml > 内置默认值）
 * 保存后立即生效，无需重启。
 */
import {
  Button,
  Card,
  Form,
  InputNumber,
  Popconfirm,
  Space,
  Switch,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import type { SelectProps } from "antd";
import { Select } from "antd";
import PageTitle from "@/components/PageTitle";
import { useCors } from "@/hooks/useCors";
import CorsAlerts from "./CorsAlerts";

export default function ManagerCors() {
  const [form] = Form.useForm();
  const cors = useCors(form);

  return (
    <div>
      <PageTitle title="跨域设置" />
      <div style={{ marginBottom: 16 }}>
        <CorsAlerts
          enabled={cors.enabled}
          source={cors.source}
          conflict={cors.conflict}
        />
      </div>
      <Card title="跨域配置" loading={cors.loading}>
        <Form
          form={form}
          layout="horizontal"
          labelCol={{ span: 4 }}
          wrapperCol={{ span: 14 }}
        >
          <Form.Item
            label="允许跨域"
            name="enabled"
            valuePropName="checked"
            tooltip="开启后按下方策略放行跨源请求；关闭时不写入任何跨域响应头"
          >
            <Switch onChange={cors.setEnabled} />
          </Form.Item>
          <Form.Item
            label="允许来源"
            name="allow_origins"
            tooltip="* 表示允许任意来源；可输入多个来源，回车确认"
          >
            <Select
              mode="tags"
              disabled={!cors.enabled}
              tokenSeparators={[",", " ", ";"]}
              placeholder="* 或 https://example.com"
              onChange={cors.setOrigins as SelectProps["onChange"]}
            />
          </Form.Item>
          <Form.Item
            label="允许携带凭证"
            name="allow_credentials"
            valuePropName="checked"
            tooltip="允许跨源请求携带 Cookie / Authorization 等凭证"
          >
            <Switch disabled={!cors.enabled} onChange={cors.setCredentials} />
          </Form.Item>
          <Form.Item
            label="预检缓存时长"
            name="max_age"
            tooltip="浏览器缓存 OPTIONS 预检结果的秒数，0 表示不缓存"
          >
            <InputNumber
              min={0}
              disabled={!cors.enabled}
              style={{ width: 200 }}
              addonAfter="秒"
            />
          </Form.Item>
          <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
            <Space>
              <Button
                type="primary"
                icon={<SaveOutlined />}
                loading={cors.saving}
                onClick={cors.save}
              >
                保存
              </Button>
              <Popconfirm
                title="重置为启动配置？"
                description="将删除后台覆盖，回退到启动配置"
                okText="确认"
                cancelText="取消"
                onConfirm={cors.reset}
              >
                <Button icon={<ReloadOutlined />} loading={cors.resetting}>
                  重置为启动配置
                </Button>
              </Popconfirm>
            </Space>
          </Form.Item>
        </Form>
      </Card>
    </div>
  );
}
