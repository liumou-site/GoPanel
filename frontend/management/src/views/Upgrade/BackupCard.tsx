/** 全量数据导出/导入卡片：跨机迁移、重装恢复。 */
import { useRef, useState } from "react";
import { Button, Card, Form, Input, message } from "antd";
import { exportAllData, importAllData } from "@/api/backup";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";

export default function BackupCard() {
  const fileRef = useRef<File | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [exporting, setExporting] = useState(false);
  const [importing, setImporting] = useState(false);

  const handleExport = async () => {
    setExporting(true);
    try {
      const blob = await exportAllData();
      const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
      downloadBlob(blob, `gopanel-data-${stamp}.zip`);
      message.success("导出完成");
    } catch (err) {
      message.error(reportError(err, "导出失败"));
    } finally {
      setExporting(false);
    }
  };

  const handleImport = async () => {
    if (!file) {
      message.warning("请选择要导入的 ZIP 备份文件");
      return;
    }
    setImporting(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await importAllData(fd);
      message.success(res.message || "导入完成，重启面板后生效");
      setFile(null);
      fileRef.current = null;
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    } finally {
      setImporting(false);
    }
  };

  return (
    <Card title="数据备份与恢复">
      <Form
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 16 }}
      >
        <Form.Item label="导出备份">
          <Button loading={exporting} onClick={handleExport}>
            导出全量数据（ZIP）
          </Button>
          <div
            style={{
              color: "var(--motrix-text-muted)",
              fontSize: 12,
              marginTop: 8,
            }}
          >
            打包 data/（sqlite 数据库、SSL 证书、上传文件等）与
            config/config.toml， 用于跨机迁移或重装恢复
          </div>
        </Form.Item>
        <Form.Item label="恢复备份">
          <Input
            type="file"
            accept=".zip"
            onChange={(e) => {
              const f = e.target.files?.[0] || null;
              fileRef.current = f;
              setFile(f);
            }}
          />
          <div
            style={{
              color: "var(--motrix-text-muted)",
              fontSize: 12,
              marginTop: 8,
            }}
          >
            上传此前导出的 gopanel-data-*.zip，将覆盖当前运行期数据与配置；
            导入后需重启面板生效
          </div>
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4 }}>
          <Button
            type="primary"
            loading={importing}
            disabled={!file}
            onClick={handleImport}
          >
            开始导入
          </Button>
        </Form.Item>
      </Form>
    </Card>
  );
}
