/** WAF 自定义规则：SecLang 规则列表 + 新增 / 编辑 / 删除 */

import {
  Button,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  message,
} from "antd";
import { useCallback, useEffect, useState } from "react";
import { createWafRule, deleteWafRule, updateWafRule } from "@/api/waf";
import { useWaf } from "@/hooks/useWaf";
import type { WafCustomRuleItem, WafCustomRuleSave } from "@/types/manager/waf";
import { reportError } from "@/utils/error";

const RULE_PLACEHOLDER =
  '例如：SecRule ARGS "@rx <script" "id:10001,phase:2,deny,status:403,msg:\'XSS 拦截\'"';

export default function RulesTab() {
  const waf = useWaf();
  const [rows, setRows] = useState<WafCustomRuleItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [enabledFilter, setEnabledFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<WafCustomRuleItem | null>(null);
  const [form] = Form.useForm<WafCustomRuleSave>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await waf.listRules({
        page,
        size: 10,
        enabled: enabledFilter,
      });
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(reportError(err, "读取规则失败"));
    } finally {
      setLoading(false);
    }
  }, [waf, page, enabledFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  const openEditor = (row?: WafCustomRuleItem) => {
    setEditing(row ?? null);
    form.setFieldsValue(
      row
        ? {
            name: row.name,
            rule: row.rule,
            enabled: row.enabled,
            remark: row.remark,
          }
        : { name: "", rule: "", enabled: "on", remark: "" },
    );
    setOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    try {
      if (editing) {
        await updateWafRule(editing.id, values);
      } else {
        await createWafRule(values);
      }
      message.success("规则已保存");
      setOpen(false);
      void load();
    } catch (err) {
      message.error(reportError(err, "保存规则失败"));
    }
  };

  const remove = async (id: number) => {
    try {
      await deleteWafRule(id);
      message.success("规则已删除");
      void load();
    } catch (err) {
      message.error(reportError(err, "删除规则失败"));
    }
  };

  return (
    <div>
      <div
        style={{
          marginBottom: 12,
          display: "flex",
          justifyContent: "space-between",
        }}
      >
        <Select
          style={{ width: 140 }}
          value={enabledFilter}
          onChange={(v) => {
            setEnabledFilter(v);
            setPage(1);
          }}
          options={[
            { value: "all", label: "全部规则" },
            { value: "on", label: "已启用" },
            { value: "off", label: "已禁用" },
          ]}
        />
        <Button type="primary" onClick={() => openEditor()}>
          新增规则
        </Button>
      </div>
      <Table<WafCustomRuleItem>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        pagination={{
          current: page,
          pageSize: 10,
          total,
          showSizeChanger: false,
          onChange: setPage,
        }}
        columns={[
          { title: "名称", dataIndex: "name", width: 160 },
          {
            title: "状态",
            dataIndex: "enabled",
            width: 90,
            render: (v: string) =>
              v === "on" ? (
                <Tag color="green">启用</Tag>
              ) : (
                <Tag color="default">禁用</Tag>
              ),
          },
          {
            title: "规则内容",
            dataIndex: "preview",
            ellipsis: true,
            render: (v: string) => (
              <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
            ),
          },
          { title: "备注", dataIndex: "remark", width: 160, ellipsis: true },
          {
            title: "操作",
            width: 140,
            render: (_, row) => (
              <Space>
                <Button size="small" onClick={() => openEditor(row)}>
                  编辑
                </Button>
                <Popconfirm
                  title="确认删除该规则？"
                  onConfirm={() => void remove(row.id)}
                >
                  <Button size="small" danger>
                    删除
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />
      <Modal
        title={editing ? "编辑规则" : "新增规则"}
        open={open}
        onOk={() => void submit()}
        onCancel={() => setOpen(false)}
        width={640}
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="name"
            label="规则名称"
            rules={[{ required: true, message: "请输入名称" }]}
          >
            <Input maxLength={64} placeholder="如：拦截 XSS 脚本标签" />
          </Form.Item>
          <Form.Item
            name="rule"
            label="规则内容（SecLang）"
            rules={[{ required: true, message: "请输入 SecLang 规则" }]}
          >
            <Input.TextArea rows={4} placeholder={RULE_PLACEHOLDER} />
          </Form.Item>
          <Form.Item name="enabled" label="状态">
            <Switch
              checkedChildren="启用"
              unCheckedChildren="禁用"
              checked={form.getFieldValue("enabled") === "on"}
              onChange={(v) => form.setFieldValue("enabled", v ? "on" : "off")}
            />
          </Form.Item>
          <Form.Item name="remark" label="备注">
            <Input maxLength={255} placeholder="可选" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
