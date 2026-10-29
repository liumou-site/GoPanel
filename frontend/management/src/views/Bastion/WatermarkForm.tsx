/**
 * 终端水印设置表单
 *
 * 水印是前端浮层：给「对着屏幕拍照外传」留一条溯源线索。
 * 文本支持占位符 {user}/{host}/{ip}/{time}，由服务端渲染后下发终端页。
 * 口径说明：录制文件（.cast）里**不含**水印，别把水印当录制防泄漏手段。
 */
import { Button, Form, Input, InputNumber, Radio, Space, Switch } from "antd";
import type { BastionWatermarkInput } from "@/types/bastion/response";

export default function WatermarkForm({
  value,
  saving,
  onSubmit,
}: {
  /** 当前配置 */
  value: BastionWatermarkInput;
  /** 保存中 */
  saving: boolean;
  /** 保存 */
  onSubmit: (v: BastionWatermarkInput) => void;
}) {
  const [form] = Form.useForm<BastionWatermarkInput>();

  return (
    <Form
      form={form}
      layout="vertical"
      initialValues={value}
      onFinish={onSubmit}
      key={`${value.enabled}-${value.text}-${value.opacity}`}
    >
      <Form.Item name="enabled" label="启用终端水印" valuePropName="checked">
        <Switch />
      </Form.Item>
      <Form.Item
        name="text"
        label="水印文本"
        extra="占位符：{user} 操作者 / {host} 主机 / {ip} 客户端地址 / {time} 时间"
        rules={[{ required: true, message: "请输入水印文本" }]}
      >
        <Input maxLength={200} placeholder="{user} · {host} · {time}" />
      </Form.Item>
      <Space size="large" wrap>
        <Form.Item name="opacity" label="不透明度（%）">
          <InputNumber min={5} max={60} />
        </Form.Item>
        <Form.Item name="font_size" label="字号（px）">
          <InputNumber min={10} max={32} />
        </Form.Item>
        <Form.Item name="style" label="排布">
          <Radio.Group
            options={[
              { label: "斜向密铺", value: "diagonal" },
              { label: "水平平铺", value: "tile" },
            ]}
          />
        </Form.Item>
      </Space>
      <Form.Item>
        <Button type="primary" htmlType="submit" loading={saving}>
          保存水印设置
        </Button>
      </Form.Item>
    </Form>
  );
}
