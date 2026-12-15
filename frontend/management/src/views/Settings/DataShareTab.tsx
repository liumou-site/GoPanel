/**
 * 系统设置 — 数据共享（安装统计上报）
 *
 * 主程序默认开启数据共享：只上报版本号、更新通道、系统 / 架构、发行包与
 * 已安装应用清单，不采集站点域名、访问日志、配置内容。此处可随时关闭，
 * 关闭后不再上报任何数据。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  Space,
  Switch,
  Tag,
  message,
} from "antd";
import {
  CloudUploadOutlined,
  LinkOutlined,
  SaveOutlined,
  SendOutlined,
} from "@ant-design/icons";
import {
  getDataShareStatus,
  reportDataShareNow,
  saveDataShareSettings,
} from "@/api/datashare";
import type { DataShareStatus } from "@/types/manager/settings/datashare";
import { formatRelativeTime } from "@/utils/format";
import { reportError } from "@/utils/error";

export default function DataShareTab() {
  const [form] = Form.useForm();
  const [status, setStatus] = useState<DataShareStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [reporting, setReporting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getDataShareStatus();
      setStatus(data);
      form.setFieldsValue({ share: data.share, remote_url: data.remote_url });
    } catch (err) {
      message.error(reportError(err, "读取数据共享设置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      const data = await saveDataShareSettings({
        share: Boolean(values.share),
        remote_url: (values.remote_url || "").trim(),
      });
      setStatus(data);
      message.success(
        values.share ? "已开启数据共享" : "已关闭数据共享，不再上报任何数据",
      );
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  const reportNow = useCallback(async () => {
    setReporting(true);
    try {
      const data = await reportDataShareNow();
      setStatus(data);
      message.success("上报成功，统计端已收到本次数据");
    } catch (err) {
      message.error(reportError(err, "上报失败"));
      load();
    } finally {
      setReporting(false);
    }
  }, [load]);

  const lastReport = status?.last_report_at
    ? formatRelativeTime(status.last_report_at)
    : "尚未成功上报";

  return (
    <Card loading={loading} title="数据共享（安装统计）">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="默认开启，可随时关闭"
        description="开启后主程序会向统计端上报：版本号、更新通道、系统 / 架构、发行包，以及已安装应用的标识与版本。不采集站点域名、访问日志、配置内容或任何业务数据；安装 ID 为随机生成，与主机名 / IP 无关。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="参与数据共享"
          name="share"
          valuePropName="checked"
          tooltip="关闭后立即停止上报；已上报的聚合数据不会因此删除"
        >
          <Switch checkedChildren="开启" unCheckedChildren="关闭" />
        </Form.Item>
        <Form.Item
          label="统计端地址"
          name="remote_url"
          tooltip="只读展示（只报版本、通道、系统架构与已安装应用清单，不做任何交互）；如需自建统计端，通过配置文件 [statistics] remote_url 或环境变量 GOPANEL_STATISTICS_REMOTE_URL 指定"
        >
          <Input
            prefix={<CloudUploadOutlined />}
            placeholder="https://statistics.gopanel.liumou.site"
            disabled
          />
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={save}
            >
              保存
            </Button>
            <Button
              icon={<SendOutlined />}
              loading={reporting}
              disabled={!status?.share}
              onClick={reportNow}
            >
              立即上报
            </Button>
            <Button
              icon={<LinkOutlined />}
              href={status?.remote_url || undefined}
              target="_blank"
              rel="noreferrer"
              disabled={!status?.remote_url}
            >
              打开统计端
            </Button>
          </Space>
        </Form.Item>
      </Form>
      <Descriptions size="small" column={1} bordered title="上报状态">
        <Descriptions.Item label="安装 ID">
          <Space size={6}>
            <span>{status?.install_id || "尚未生成"}</span>
            <Tag color="default">统计端去重口径</Tag>
          </Space>
        </Descriptions.Item>
        <Descriptions.Item label="最近上报">{lastReport}</Descriptions.Item>
        <Descriptions.Item label="应用商店排序">
          {status?.rank_enabled ? (
            <Tag color="green">已对接安装次数排序</Tag>
          ) : (
            <Tag color="orange">
              未对接（统计端暂无数据或不可达，排序按名称）
            </Tag>
          )}
        </Descriptions.Item>
        {status?.last_error ? (
          <Descriptions.Item label="最近错误">
            <span style={{ color: "var(--danger)" }}>{status.last_error}</span>
          </Descriptions.Item>
        ) : null}
      </Descriptions>
    </Card>
  );
}
