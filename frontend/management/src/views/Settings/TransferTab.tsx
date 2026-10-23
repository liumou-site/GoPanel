/**
 * 系统设置 — 配置导入导出
 *
 * 迁移面板设置（访问地址 / 自定义 DNS / 登录背景 / 时间同步 / 镜像站）：
 * - 导出：下载 JSON 配置包，用于换机、复制部署或留档；
 * - 导入：先看逐项差异，再勾选要应用的项 —— 只覆盖选中的设置，
 *   其余本机配置保持不动；未应用的项会带回原因。
 *
 * 刻意不覆盖的东西（页面上明说，别让人以为「导全了」）：
 * 业务数据（用全量数据备份）、config.toml 的白名单类配置（只能 shell 改）、
 * 安全入口 / IP 白名单 / 终端安全码 / API 密钥等凭据。
 */
import { useState } from "react";
import { Alert, Button, Card, Space, Typography, Upload, message } from "antd";
import { DownloadOutlined, InboxOutlined } from "@ant-design/icons";
import type { UploadFile } from "antd/es/upload/interface";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import {
  exportSettingsBundle,
  importSettingsBundle,
  previewSettingsImport,
} from "@/api/settings_transfer";
import type {
  TransferPlan,
  TransferResult,
} from "@/types/manager/settings/transfer";
import TransferPreviewPanel from "./TransferPreviewPanel";
import TransferResultCard from "./TransferResultCard";

export default function TransferTab() {
  const [file, setFile] = useState<UploadFile | null>(null);
  const [plan, setPlan] = useState<TransferPlan | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [result, setResult] = useState<TransferResult | null>(null);
  const [busy, setBusy] = useState(false);

  const rawFile = () => file?.originFileObj as File | undefined;

  /** 清空当前配置包与解析结果 */
  const resetBundle = () => {
    setFile(null);
    setPlan(null);
    setResult(null);
    setSelected([]);
  };

  const doExport = async () => {
    try {
      const blob = await exportSettingsBundle();
      const stamp = new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "");
      downloadBlob(blob, `gopanel-settings-${stamp}.json`);
      message.success("配置包已导出");
    } catch (err) {
      message.error(reportError(err, "导出配置失败"));
    }
  };

  const doPreview = async () => {
    const raw = rawFile();
    if (!raw) {
      message.warning("请先选择配置包文件");
      return;
    }
    setBusy(true);
    try {
      const next = await previewSettingsImport(raw);
      setPlan(next);
      setResult(null);
      setSelected(
        next.items.filter((item) => item.selected).map((item) => item.key),
      );
      if (!next.applicable) {
        message.info("包内没有需要应用的项（可能与本机完全一致）");
      }
    } catch (err) {
      setPlan(null);
      message.error(reportError(err, "解析配置包失败"));
    } finally {
      setBusy(false);
    }
  };

  const doImport = async () => {
    const raw = rawFile();
    if (!raw) {
      return;
    }
    if (selected.length === 0) {
      message.warning("请至少勾选一个配置项");
      return;
    }
    setBusy(true);
    try {
      const next = await importSettingsBundle(raw, selected);
      setResult(next);
      if (next.failed.length === 0) {
        message.success(`已应用 ${next.applied.length} 项配置`);
      } else {
        message.warning(
          `已应用 ${next.applied.length} 项，${next.failed.length} 项未应用`,
        );
      }
      // 重新预览：让差异表反映导入后的真实状态
      setPlan(await previewSettingsImport(raw));
      setSelected([]);
    } catch (err) {
      message.error(reportError(err, "导入配置失败"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Space direction="vertical" size={16} style={{ width: "100%" }}>
      <Card
        title="导出配置"
        extra={
          <Button type="primary" icon={<DownloadOutlined />} onClick={doExport}>
            导出并下载
          </Button>
        }
      >
        <Alert
          type="info"
          showIcon
          message="导出的是一份面板设置 JSON（访问地址 / 自定义 DNS / 登录背景 / 时间同步 / 镜像站），可用于换机或复制部署。"
          description={
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              不含业务数据（站点 / 证书 / 数据库 / 用户等，请用「软件升级 →
              全量数据备份」）、 config.toml 的白名单类配置（[terminal]
              allow_ips、[filemanager] root、 [pathguard] dirs 只能由宿主机
              shell 修改），以及安全入口 / IP 白名单 / 终端安全码 / API
              密钥等凭据。
            </Typography.Paragraph>
          }
        />
      </Card>

      <Card title="导入配置">
        <Space direction="vertical" size={16} style={{ width: "100%" }}>
          <Alert
            type="warning"
            showIcon
            message="导入只覆盖你勾选的配置项，其余本机设置保持不变。"
            description="时间同步只保存 NTP 服务器列表，不会顺带校准本机时钟；自定义 DNS 会立即写入 resolv.conf（系统托管时会有提示）。"
          />
          <Upload.Dragger
            accept=".json"
            maxCount={1}
            multiple={false}
            disabled={busy}
            beforeUpload={(f) => {
              setFile(f as UploadFile);
              setPlan(null);
              setResult(null);
              setSelected([]);
              return false;
            }}
            onRemove={resetBundle}
            fileList={file ? [{ uid: "-1", name: file.name }] : []}
          >
            <p className="ant-upload-drag-icon">
              <InboxOutlined />
            </p>
            <p className="ant-upload-text">
              点击或拖拽 gopanel-settings-*.json 到此处
            </p>
            <p className="ant-upload-hint">
              上传后先显示逐项差异，确认无误再应用
            </p>
          </Upload.Dragger>

          <Space>
            <Button onClick={doPreview} loading={busy} disabled={!file}>
              解析并比对
            </Button>
            <Button
              type="primary"
              onClick={doImport}
              loading={busy}
              disabled={!plan || selected.length === 0}
            >
              应用选中项（{selected.length}）
            </Button>
          </Space>

          {plan && (
            <TransferPreviewPanel
              plan={plan}
              selected={selected}
              onSelect={setSelected}
            />
          )}
          {result && <TransferResultCard result={result} />}
        </Space>
      </Card>
    </Space>
  );
}
