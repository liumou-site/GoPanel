/** 数据备份与恢复面板（升级区域第二行右半）：跨机迁移、重装恢复。 */
import { useState } from "react";
import { Button, Form, message } from "antd";
import { exportAllData, importAllData } from "@/api/backup";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import UpgradeFilePicker from "./UpgradeFilePicker";
import "./upgrade.css";

/** 备份包扩展名（与后端导出产物一致） */
const BACKUP_ACCEPT = ".zip";

export default function BackupPanel() {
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
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    } finally {
      setImporting(false);
    }
  };

  return (
    <section className="upgrade-pane">
      <div className="upgrade-pane-head">
        <span className="upgrade-pane-title">数据备份与恢复</span>
      </div>
      <Form
        layout="horizontal"
        labelCol={{ flex: "96px" }}
        wrapperCol={{ flex: "auto" }}
      >
        <Form.Item label="导出备份">
          <Button loading={exporting} onClick={handleExport}>
            导出全量数据（ZIP）
          </Button>
          <p className="upgrade-hint">
            打包 data/（sqlite 数据库、SSL 证书、上传文件等）与
            config/config.toml， 用于跨机迁移或重装恢复
          </p>
        </Form.Item>
        <Form.Item label="恢复备份">
          <UpgradeFilePicker
            file={file}
            accept={BACKUP_ACCEPT}
            title="点击或拖拽备份文件到此处"
            hint="支持此前导出的 gopanel-data-*.zip 备份包"
            disabled={importing}
            onFileChange={setFile}
          />
          <p className="upgrade-hint">
            上传此前导出的 gopanel-data-*.zip，将覆盖当前运行期数据与配置；
            导入后需重启面板生效
          </p>
        </Form.Item>
        <Form.Item label=" " colon={false}>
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
    </section>
  );
}
