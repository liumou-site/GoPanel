/** 网站公共信息（类型 + 名称）：服务选择步与网站信息步共用 */
import { Form, Input, Radio } from "antd";
import SiteTypeHelp from "./SiteTypeHelp";

/** 网站类型选项 */
export const TYPE_OPTIONS = [
  { value: "reverse", label: "反向代理" },
  { value: "static", label: "静态网站" },
  { value: "sub_site", label: "子网站" },
  { value: "tcp_udp", label: "TCP/UDP 代理" },
];

export default function ProxyCommonFields() {
  return (
    <>
      <Form.Item
        label="网站类型"
        name="type"
        rules={[{ required: true, message: "请选择网站类型" }]}
        tooltip={{
          title: <SiteTypeHelp />,
          placement: "leftTop",
        }}
      >
        <Radio.Group options={TYPE_OPTIONS} optionType="button" />
      </Form.Item>
      <Form.Item
        label="网站名称"
        name="name"
        rules={[{ required: true, message: "请输入网站名称" }]}
      >
        <Input placeholder="如：my-web" />
      </Form.Item>
    </>
  );
}
