/** 应用自动更新面板：周期扫描可更新应用并自动升级 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Form,
  InputNumber,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from "antd";
import {
  ReloadOutlined,
  SaveOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import {
  getStoreAutoUpdate,
  runStoreAutoUpdate,
  saveStoreAutoUpdate,
} from "@/api/automation";
import type {
  StoreAutoUpdateData,
  StoreAutoUpdateRecord,
} from "@/types/automation";
import { reportError } from "@/utils/error";

function formatTs(ts?: number) {
  if (!ts) return "—";
  return new Date(ts * 1000).toLocaleString();
}

function renderList(title: string, items: string[] | null | undefined) {
  if (!items || items.length === 0) return <span className="cell-sub">无</span>;
  return (
    <Space wrap size={[4, 4]}>
      {items.map((item) => (
        <Tag key={`${title}-${item}`}>{item}</Tag>
      ))}
    </Space>
  );
}

export default function StoreAutoUpdatePanel() {
  const [autoForm] = Form.useForm();
  const [autoData, setAutoData] = useState<StoreAutoUpdateData | null>(null);
  const [loadingAuto, setLoadingAuto] = useState(false);
  const [savingAuto, setSavingAuto] = useState(false);
  const [runningNow, setRunningNow] = useState(false);

  const loadAuto = useCallback(async () => {
    setLoadingAuto(true);
    try {
      const data = await getStoreAutoUpdate();
      setAutoData(data);
      autoForm.setFieldsValue({
        enabled: data.settings.enabled,
        interval_minutes: data.settings.interval_minutes,
      });
    } catch (err) {
      message.error(reportError(err, "读取应用自动更新设置失败"));
    } finally {
      setLoadingAuto(false);
    }
  }, [autoForm]);

  useEffect(() => {
    void loadAuto();
  }, [loadAuto]);

  const saveAuto = useCallback(async () => {
    const values = await autoForm.validateFields();
    setSavingAuto(true);
    try {
      await saveStoreAutoUpdate({
        enabled: !!values.enabled,
        interval_minutes: Number(values.interval_minutes || 360),
      });
      message.success("应用自动更新设置已保存");
      await loadAuto();
    } catch (err) {
      message.error(reportError(err, "保存应用自动更新设置失败"));
    } finally {
      setSavingAuto(false);
    }
  }, [autoForm, loadAuto]);

  const runAutoNow = useCallback(async () => {
    setRunningNow(true);
    try {
      await runStoreAutoUpdate();
      message.success("已开始检查并自动更新应用");
      setAutoData((prev) => (prev ? { ...prev, running: true } : prev));
      window.setTimeout(() => {
        void loadAuto();
      }, 1500);
    } catch (err) {
      message.error(reportError(err, "触发自动更新失败"));
    } finally {
      setRunningNow(false);
    }
  }, [loadAuto]);

  const record: StoreAutoUpdateRecord | undefined = autoData?.record;

  return (
    <Card loading={loadingAuto} title="应用自动更新">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="基于现有「检查更新」能力：后台按周期扫描已安装应用，发现可更新版本后自动触发一键更新（逐个执行，失败会记录原因）。开启前请确认应用数据已备份。"
      />
      <Form
        form={autoForm}
        layout="horizontal"
        labelCol={{ span: 5 }}
        wrapperCol={{ span: 17 }}
      >
        <Form.Item label="启用自动更新" name="enabled" valuePropName="checked">
          <Switch />
        </Form.Item>
        <Form.Item
          label="检查周期（分钟）"
          name="interval_minutes"
          tooltip="最小 5 分钟，默认 360 分钟（6 小时），最大 7 天"
        >
          <InputNumber min={5} max={10080} />
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 5, span: 17 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={savingAuto}
              onClick={() => void saveAuto()}
            >
              保存设置
            </Button>
            <Button
              icon={<ThunderboltOutlined />}
              loading={runningNow || !!autoData?.running}
              onClick={() => void runAutoNow()}
            >
              立即检查并更新
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => void loadAuto()}>
              刷新记录
            </Button>
          </Space>
        </Form.Item>
      </Form>
      {record && record.started_at ? (
        <Descriptions size="small" column={2} bordered style={{ marginTop: 8 }}>
          <Descriptions.Item label="最近运行">
            {formatTs(record.started_at)} ~ {formatTs(record.finished_at)}
          </Descriptions.Item>
          <Descriptions.Item label="触发方式">
            {record.trigger === "manual" ? "手动触发" : "定时任务"}
          </Descriptions.Item>
          <Descriptions.Item label="检查应用数">
            {record.checked}
          </Descriptions.Item>
          <Descriptions.Item label="可更新数">
            {record.upgradable}
          </Descriptions.Item>
          <Descriptions.Item label="已更新" span={2}>
            {renderList("upgraded", record.upgraded)}
          </Descriptions.Item>
          <Descriptions.Item label="已跳过" span={2}>
            {renderList("skipped", record.skipped)}
          </Descriptions.Item>
          <Descriptions.Item label="失败" span={2}>
            {renderList("failed", record.failed)}
          </Descriptions.Item>
          <Descriptions.Item label="任务 ID" span={2}>
            {record.task_id || "—"}
          </Descriptions.Item>
          {record.message ? (
            <Descriptions.Item label="结果摘要" span={2}>
              {record.message}
            </Descriptions.Item>
          ) : null}
        </Descriptions>
      ) : (
        <Typography.Text type="secondary">尚无自动更新运行记录</Typography.Text>
      )}
    </Card>
  );
}
