/**
 * 应用商店 — GitHub 加速
 * 仅影响应用商店 type=binary 且下载源为 GitHub 的应用：
 * API 解析 release 资产 → 内置/动态镜像测速 → 失败回落直连。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Space,
  Switch,
  Table,
  Tag,
  message,
} from "antd";
import { DownloadOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import GithubSitePanel from "./GithubSitePanel";
import {
  getGithubAccel,
  probeGithubAccel,
  saveGithubAccel,
} from "@/api/github_accel";
import type {
  GithubAccelProbeView,
  GithubAccelSettings,
  MirrorProbeResult,
  SaveGithubAccelParams,
} from "@/types/manager/settings/github_accel";
import { reportError } from "@/utils/error";

const toLines = (items?: string[]) => (items || []).join("\n");
const splitLines = (value: unknown) =>
  String(value || "")
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);

export default function GithubAccelPanel() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [probing, setProbing] = useState(false);
  const [probe, setProbe] = useState<GithubAccelProbeView | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const cfg: GithubAccelSettings = await getGithubAccel();
      form.setFieldsValue({
        enabled: cfg.enabled,
        mirror_api_url: cfg.mirror_api_url || "",
        mirrors: toLines(cfg.mirrors),
        probe_interval_minutes: cfg.probe_interval_minutes,
        download_timeout_seconds: cfg.download_timeout_seconds,
        race_download: cfg.race_download,
      });
    } catch (err) {
      message.error(reportError(err, "读取 GitHub 加速设置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    const payload: SaveGithubAccelParams = {
      enabled: Boolean(values.enabled),
      mirror_api_url: (values.mirror_api_url || "").trim(),
      mirrors: splitLines(values.mirrors),
      probe_interval_minutes: Number(values.probe_interval_minutes),
      download_timeout_seconds: Number(values.download_timeout_seconds),
      race_download: Boolean(values.race_download),
    };
    setSaving(true);
    try {
      const saved = await saveGithubAccel(payload);
      form.setFieldsValue({
        mirrors: toLines(saved.mirrors),
        mirror_api_url: saved.mirror_api_url,
      });
      message.success("GitHub 加速设置已保存");
      setProbe(null);
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  const test = useCallback(async () => {
    setProbing(true);
    try {
      setProbe(await probeGithubAccel());
    } catch (err) {
      message.error(reportError(err, "测速失败"));
    } finally {
      setProbing(false);
    }
  }, []);

  const columns = [
    { title: "节点", dataIndex: "name", key: "name" },
    { title: "地址", dataIndex: "prefix", key: "prefix" },
    {
      title: "状态",
      key: "reachable",
      render: (_: unknown, row: MirrorProbeResult) =>
        row.reachable ? (
          <Tag color="green">可达 {row.latency_ms}ms</Tag>
        ) : (
          <Tag color="error">{row.error || "不可达"}</Tag>
        ),
    },
  ];

  return (
    <Space orientation="vertical" size={16} style={{ width: "100%" }}>
      <Card loading={loading} title="GitHub 加速">
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="只加速 GitHub 二进制应用"
          description="安装/升级时先用 GitHub API 解析 release 资产直链，再按测速排名尝试镜像；全部失败自动回落直连。非 GitHub 源、Docker 应用与离线安装不受影响。"
        />
        <Form
          form={form}
          layout="horizontal"
          labelCol={{ span: 5 }}
          wrapperCol={{ span: 15 }}
        >
          <Form.Item
            label="启用加速"
            name="enabled"
            valuePropName="checked"
            extra="关闭后所有下载回退原有直连行为"
          >
            <Switch />
          </Form.Item>
          <Form.Item
            label="节点列表 API"
            name="mirror_api_url"
            extra="纯文本每行一个 https 前缀，或 JSON 字符串数组；留空表示只用内置镜像"
          >
            <Input
              placeholder="https://proxy-pool.fit2.fun/github"
              allowClear
            />
          </Form.Item>
          <Form.Item
            label="内置镜像"
            name="mirrors"
            extra="一行一个 https 前缀；最多 10 个，测速后按延迟排序"
          >
            <Input.TextArea
              rows={5}
              placeholder={"https://ghfast.top/\nhttps://ghp.fit2.fun/"}
            />
          </Form.Item>
          <Form.Item label="测速间隔" name="probe_interval_minutes">
            <InputNumber min={1} max={1440} addonAfter="分钟" />
          </Form.Item>
          <Form.Item label="下载超时" name="download_timeout_seconds">
            <InputNumber min={30} max={1800} addonAfter="秒" />
          </Form.Item>
          <Form.Item
            label="双路竞速"
            name="race_download"
            valuePropName="checked"
            extra="同时尝试前两个候选，先完成且校验通过者胜出"
          >
            <Switch />
          </Form.Item>
          <Form.Item wrapperCol={{ offset: 5, span: 15 }}>
            <Space>
              <Button
                type="primary"
                icon={<SaveOutlined />}
                loading={saving}
                onClick={() => void save()}
              >
                保存
              </Button>
              <Button
                icon={<DownloadOutlined />}
                loading={probing}
                onClick={() => void test()}
              >
                测试测速
              </Button>
            </Space>
          </Form.Item>
        </Form>
        {probe ? (
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            message={`测速目标：${probe.target}`}
            description="这里只做 HEAD 探测，不下载正文；实际下载仍会校验摘要与 tar.gz 结构。"
          />
        ) : null}
        {probe ? (
          <Table
            size="small"
            rowKey="prefix"
            pagination={false}
            dataSource={probe.results}
            columns={columns}
          />
        ) : null}
      </Card>
      <GithubSitePanel />
    </Space>
  );
}
