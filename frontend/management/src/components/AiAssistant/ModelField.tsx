/**
 * 模型选择字段：官方服务商只能从官方清单下拉选择，自定义地址由用户手填。
 * 两种模式互斥渲染，官方模式不提供任何手填模型名的入口。
 */
import { Alert, Button, Form, Input, Select, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";

const { Text } = Typography;

interface Props {
  official: boolean;
  models: string[];
  modelsLoading: boolean;
  modelError: string;
  onRefresh: () => void;
}

export default function ModelField(props: Props) {
  const { official, models, modelsLoading, modelError, onRefresh } = props;
  return (
    <>
      {official ? (
        <Form.Item
          name="model"
          label="模型"
          rules={[{ required: true, message: "请从官方模型清单选择" }]}
          extra={
            <div className="ai-model-extra">
              <Text type="secondary">
                清单实时来自官方接口，不支持自定义填写
              </Text>
              <Button
                type="link"
                size="small"
                icon={<ReloadOutlined />}
                loading={modelsLoading}
                onClick={onRefresh}
              >
                刷新清单
              </Button>
            </div>
          }
        >
          <Select
            showSearch
            loading={modelsLoading}
            placeholder="从官方模型清单选择"
            options={models.map((item) => ({ label: item, value: item }))}
            notFoundContent={
              modelsLoading
                ? "正在获取官方模型清单..."
                : "请先填写 API Key 后点击「刷新清单」"
            }
          />
        </Form.Item>
      ) : (
        <Form.Item
          name="model"
          label="模型"
          rules={[{ required: true, message: "请填写模型名称" }]}
          extra="自定义地址通常不提供模型清单接口，模型名请按服务商文档手动填写"
        >
          <Input placeholder="如 deepseek-chat、mimo-v2.6-pro" />
        </Form.Item>
      )}
      {modelError && <Alert type="warning" showIcon message={modelError} />}
    </>
  );
}
