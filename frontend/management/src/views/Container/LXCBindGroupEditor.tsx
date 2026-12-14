/** 绑定组编辑 · 宿主机目录行编辑器。 */
import {
  Button,
  Checkbox,
  Col,
  Empty,
  Input,
  Row,
  Space,
  Typography,
} from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import type { LXCBindMount } from "@/types/container/lxc_image";

/** 受控的绑定条目编辑器，供绑定组新建 / 编辑复用。 */
export function LXCBindGroupEditor({
  binds,
  onChange,
  disabled,
}: {
  binds: LXCBindMount[];
  onChange: (binds: LXCBindMount[]) => void;
  disabled?: boolean;
}) {
  const patch = (index: number, next: Partial<LXCBindMount>) => {
    onChange(binds.map((row, i) => (i === index ? { ...row, ...next } : row)));
  };
  const remove = (index: number) => {
    onChange(binds.filter((_, i) => i !== index));
  };
  return (
    <Space direction="vertical" size={8} style={{ width: "100%" }}>
      <Row justify="space-between" align="middle">
        <Col>
          <Typography.Text type="secondary">
            组内每条配置都是宿主机目录到容器内路径，可分别设置只读 / 读写。
          </Typography.Text>
        </Col>
        <Col>
          <Button
            size="small"
            type="dashed"
            icon={<PlusOutlined />}
            disabled={disabled}
            onClick={() =>
              onChange([...binds, { source: "", target: "", readonly: false }])
            }
          >
            添加目录
          </Button>
        </Col>
      </Row>
      {binds.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="尚未添加绑定目录"
        />
      ) : null}
      {binds.map((row, index) => (
        <Row gutter={8} key={index} align="middle">
          <Col span={10}>
            <Input
              disabled={disabled}
              placeholder="宿主机目录，如 /vdb/data"
              value={row.source}
              onChange={(e) => patch(index, { source: e.target.value })}
            />
          </Col>
          <Col span={8}>
            <Input
              disabled={disabled}
              placeholder="容器内路径，如 /data"
              value={row.target}
              onChange={(e) => patch(index, { target: e.target.value })}
            />
          </Col>
          <Col span={4}>
            <Checkbox
              disabled={disabled}
              checked={Boolean(row.readonly)}
              onChange={(e) => patch(index, { readonly: e.target.checked })}
            >
              只读
            </Checkbox>
          </Col>
          <Col span={2}>
            <Button
              danger
              type="text"
              disabled={disabled}
              icon={<DeleteOutlined />}
              aria-label="删除绑定"
              onClick={() => remove(index)}
            />
          </Col>
        </Row>
      ))}
    </Space>
  );
}
