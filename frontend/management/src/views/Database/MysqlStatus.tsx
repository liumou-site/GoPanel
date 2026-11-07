/** MySQL 状态与参数：运行指标 + 可编辑参数 + 远程访问开关 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Descriptions,
  Form,
  InputNumber,
  Popconfirm,
  Space,
  Spin,
  Table,
  Tag,
  message,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  getMysqlRemoteAccess,
  getMysqlStatus,
  getMysqlVariables,
  updateMysqlVariables,
} from "@/api/database_mysql";
import type {
  MysqlStatus,
  MysqlVariables,
} from "@/types/database/response_engines";

const VAR_EDITABLE: Record<string, { label: string; min?: number }> = {
  max_connections: { label: "最大连接数", min: 1 },
  innodb_buffer_pool_size: { label: "InnoDB 缓冲池大小" },
  slow_query_log: { label: "慢查询日志开关" },
  long_query_time: { label: "慢查询阈值(秒)" },
  wait_timeout: { label: "连接空闲超时(秒)" },
  sort_buffer_size: { label: "排序缓冲区" },
  join_buffer_size: { label: "连接缓冲区" },
  read_buffer_size: { label: "读缓冲区" },
  thread_cache_size: { label: "线程缓存" },
  tmp_table_size: { label: "临时表大小" },
  key_buffer_size: { label: "MyISAM 键缓冲区" },
};

export default function MysqlStatusPanel({ instance }: { instance: string }) {
  const [status, setStatus] = useState<MysqlStatus | null>(null);
  const [vars, setVars] = useState<MysqlVariables | null>(null);
  const [remote, setRemote] = useState<boolean | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [s, v, r] = await Promise.all([
        getMysqlStatus(instance),
        getMysqlVariables(instance),
        getMysqlRemoteAccess(instance),
      ]);
      setStatus(s);
      setVars(v);
      setRemote(r.enabled);
      form.setFieldsValue(v);
    } catch (err) {
      message.error(reportError(err, "加载状态失败"));
    } finally {
      setLoading(false);
    }
  }, [instance, form]);

  useEffect(() => {
    load();
  }, [load]);

  const saveVars = async () => {
    try {
      const values = await form.validateFields();
      setSaving(true);
      await updateMysqlVariables({
        instance_uuid: instance,
        variables: Object.entries(values).map(([param, value]) => ({
          param,
          value: String(value),
        })),
      });
      message.success("参数已更新（部分参数需重启实例生效）");
      load();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "更新参数失败"));
    } finally {
      setSaving(false);
    }
  };

  if (loading) return <Spin style={{ margin: 40 }} />;

  const statusItems = status
    ? [
        ["运行时长(秒)", status.uptime],
        ["当前连接数", status.threads_connected],
        ["历史最大连接数", status.max_used_connections],
        ["累计请求数", status.questions],
        ["累计接收字节", status.bytes_received],
        ["累计发送字节", status.bytes_sent],
        ["慢查询数", status.slow_queries],
        ["InnoDB 缓冲池读取", status.innodb_buffer_pool_reads],
        ["InnoDB 缓冲池命中请求", status.innodb_buffer_pool_read_requests],
      ].map(([k, v]) => ({
        key: k as string,
        label: k as string,
        children: v as string,
      }))
    : [];

  const varRows = vars
    ? Object.keys(VAR_EDITABLE).map((param) => ({
        param,
        value: vars[param as keyof MysqlVariables],
      }))
    : [];

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Popconfirm
          title="确认保存参数修改？"
          description="部分参数即时生效，部分需重启实例"
          onConfirm={saveVars}
        >
          <Button type="primary" loading={saving}>
            保存参数
          </Button>
        </Popconfirm>
      </Space>
      <Descriptions
        title="运行状态"
        size="small"
        bordered
        column={{ xs: 1, sm: 2, md: 3 }}
        items={statusItems}
        style={{ marginBottom: 24 }}
      />
      <Form form={form} layout="vertical">
        <Table
          rowKey="param"
          size="small"
          pagination={false}
          dataSource={varRows}
          columns={[
            {
              title: "参数",
              dataIndex: "param",
              width: 280,
              render: (p: string) => (
                <span>
                  {VAR_EDITABLE[p].label}{" "}
                  <code style={{ color: "var(--text-2)" }}>{p}</code>
                </span>
              ),
            },
            {
              title: "当前值",
              dataIndex: "value",
              width: 160,
              render: (v: string) => <code>{v}</code>,
            },
            {
              title: "新值",
              width: 200,
              render: (_: unknown, r: { param: string }) => (
                <Form.Item name={r.param} noStyle>
                  <InputNumber style={{ width: "100%" }} />
                </Form.Item>
              ),
            },
          ]}
        />
      </Form>
      {remote !== null && (
        <div style={{ marginTop: 16 }}>
          <Space>
            <span>root 远程访问（%）</span>
            <Tag color={remote ? "green" : "default"}>
              {remote ? "已开启" : "未开启"}
            </Tag>
            <span style={{ color: "var(--text-3)" }}>
              调整远程访问请到「账号」页管理 root@% 授权
            </span>
          </Space>
        </div>
      )}
    </div>
  );
}
