/** LXC 创建表单 · 宿主机目录绑定挂载列表（类似 docker -v）。 */
import {
  Button,
  Checkbox,
  Col,
  Form,
  Input,
  message,
  Row,
  Space,
  Typography,
} from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { useState } from "react";
import type { LXCBindGroup } from "@/types/container/lxc_bind_group";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { LXCBindGroupManageModal } from "./LXCBindGroupManageModal";
import { LXCBindGroupPicker } from "./LXCBindGroupPicker";

export function LXCBindFields() {
  const form = Form.useFormInstance();
  const [manageOpen, setManageOpen] = useState(false);
  const [groupsReload, setGroupsReload] = useState(0);

  const importGroup = (group: LXCBindGroup) => {
    const current =
      (form.getFieldValue("binds") as LXCBindMount[] | undefined) ?? [];
    const next = current.filter(
      (row) => row?.source?.trim() || row?.target?.trim(),
    );
    let added = 0;
    let skipped = 0;
    for (const bind of group.binds) {
      const sameSource = next.some(
        (row) => String(row.source ?? "").trim() === bind.source,
      );
      const sameTarget = next.some(
        (row) => String(row.target ?? "").trim() === bind.target,
      );
      if (sameSource || sameTarget) {
        skipped += 1;
        continue;
      }
      next.push({ ...bind });
      added += 1;
    }
    form.setFieldValue("binds", next);
    if (added > 0) {
      message.success(`已从 ${group.name} 导入 ${added} 条绑定`);
    }
    if (skipped > 0) {
      message.warning(`${skipped} 条与现有配置重复或冲突，已跳过`);
    }
    if (added === 0 && skipped === 0) {
      message.info(`${group.name} 没有可导入的条目`);
    }
  };

  return (
    <>
      <Form.List name="binds">
        {(fields, { add, remove }) => (
          <Space direction="vertical" size={8} style={{ width: "100%" }}>
            <Row justify="space-between" align="middle">
              <Col>
                <Typography.Text strong>宿主机目录绑定</Typography.Text>
                <Typography.Text type="secondary" style={{ marginLeft: 8 }}>
                  目录只挂载、不复制，可分别为只读或读写
                </Typography.Text>
              </Col>
              <Col>
                <Button
                  size="small"
                  type="dashed"
                  icon={<PlusOutlined />}
                  onClick={() => add({ readonly: false })}
                >
                  添加目录
                </Button>
              </Col>
            </Row>
            <LXCBindGroupPicker
              actionLabel="导入绑定组"
              refreshKey={groupsReload}
              onAction={importGroup}
              onManage={() => setManageOpen(true)}
            />
            {fields.length === 0 ? (
              <Typography.Text type="secondary">
                未配置绑定目录。可稍后在容器「更多 → 目录绑定」中修改。
              </Typography.Text>
            ) : null}
            {fields.map(({ key, name }) => (
              <Row gutter={8} key={key} align="middle">
                <Col span={10}>
                  <Form.Item
                    name={[name, "source"]}
                    rules={[
                      { required: true, message: "填写宿主机目录" },
                      {
                        pattern: /^\/(?!.*\.\.).+$/,
                        message: "必须是绝对路径，且不能包含 ..",
                      },
                    ]}
                    style={{ marginBottom: 0 }}
                  >
                    <Input placeholder="宿主机目录，如 /vdb/data" />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    name={[name, "target"]}
                    rules={[
                      { required: true, message: "填写容器内路径" },
                      {
                        pattern: /^\/(?!.*\.\.).+$/,
                        message: "必须是绝对路径，且不能包含 ..",
                      },
                    ]}
                    style={{ marginBottom: 0 }}
                  >
                    <Input placeholder="容器内路径，如 /data" />
                  </Form.Item>
                </Col>
                <Col span={4}>
                  <Form.Item
                    name={[name, "readonly"]}
                    valuePropName="checked"
                    style={{ marginBottom: 0 }}
                  >
                    <Checkbox>只读</Checkbox>
                  </Form.Item>
                </Col>
                <Col span={2}>
                  <Button
                    danger
                    type="text"
                    icon={<DeleteOutlined />}
                    aria-label="删除绑定"
                    onClick={() => remove(name)}
                  />
                </Col>
              </Row>
            ))}
          </Space>
        )}
      </Form.List>
      <LXCBindGroupManageModal
        open={manageOpen}
        onClose={() => setManageOpen(false)}
        onChanged={() => setGroupsReload((value) => value + 1)}
      />
    </>
  );
}
