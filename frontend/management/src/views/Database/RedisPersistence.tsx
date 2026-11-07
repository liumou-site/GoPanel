/** Redis 持久化配置：AOF / RDB 快照 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Form, Input, Radio, Select, Space, Spin, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  getRedisPersistence,
  updateRedisPersistence,
} from "@/api/database_nosql";
import type { RedisPersistenceView } from "@/types/database/response_engines";

export default function RedisPersistence({ instance }: { instance: string }) {
  const [data, setData] = useState<RedisPersistenceView | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [mode, setMode] = useState<"aof" | "rdb">("aof");
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const p = await getRedisPersistence(instance);
      setData(p);
      form.setFieldsValue({
        appendonly: p.appendonly === "yes",
        appendfsync: p.appendfsync || "everysec",
        save: p.save,
      });
    } catch (err) {
      message.error(reportError(err, "加载持久化配置失败"));
    } finally {
      setLoading(false);
    }
  }, [instance, form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      if (mode === "aof") {
        await updateRedisPersistence({
          instance_uuid: instance,
          type: "aof",
          appendonly: v.appendonly ? "yes" : "no",
          appendfsync: v.appendfsync,
        });
      } else {
        await updateRedisPersistence({
          instance_uuid: instance,
          type: "rdb",
          save: v.save,
        });
      }
      message.success("持久化配置已更新，重启实例后生效");
      load();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "更新失败"));
    } finally {
      setSaving(false);
    }
  };

  if (loading && !data) return <Spin style={{ margin: 40 }} />;

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Radio.Group value={mode} onChange={(e) => setMode(e.target.value)}>
          <Radio.Button value="aof">AOF</Radio.Button>
          <Radio.Button value="rdb">RDB 快照</Radio.Button>
        </Radio.Group>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Button type="primary" loading={saving} onClick={save}>
          保存
        </Button>
      </Space>
      <Form form={form} layout="vertical" style={{ maxWidth: 520 }}>
        {mode === "aof" ? (
          <>
            <Form.Item
              name="appendonly"
              label="开启 AOF"
              valuePropName="checked"
            >
              <Input type="checkbox" style={{ width: 20 }} />
            </Form.Item>
            <Form.Item name="appendfsync" label="AOF 同步策略">
              <Select
                options={[
                  {
                    value: "always",
                    label: "always - 每次写入立即同步（最安全）",
                  },
                  { value: "everysec", label: "everysec - 每秒同步（推荐）" },
                  { value: "no", label: "no - 交给操作系统（最快）" },
                ]}
              />
            </Form.Item>
          </>
        ) : (
          <Form.Item
            name="save"
            label="RDB 快照规则"
            extra="格式：<秒数> <变更数>，多个规则以空格分隔，如 900 1 300 10 60 10000；留空表示关闭 RDB"
          >
            <Input placeholder="900 1 300 10 60 10000" />
          </Form.Item>
        )}
      </Form>
      <div style={{ color: "var(--text-3)", fontSize: 12 }}>
        注意：持久化参数通过 CONFIG SET
        应用，重启实例后生效；仅支持本机容器实例完整验证。
      </div>
    </div>
  );
}
