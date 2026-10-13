/** 数据备份与恢复面板（升级区域第二行右半）：跨机迁移、重装恢复。
 *
 * 导出与导入都走后台任务：包动辄几百 MB，同步请求会撞前端 15 秒超时。
 * 这里只负责创建任务，随后用任务进度弹窗（TaskProgress）看实时日志；
 * 导出任务成功后由前端触发生成产物下载链接。
 */
import { useState } from "react";
import { Button, Form, message, Modal } from "antd";
import {
  createExportTask,
  createImportTask,
  downloadBackup,
} from "@/api/backup";
import { reportError } from "@/utils/error";
import TaskProgress from "@/components/TaskProgress";
import UpgradeFilePicker from "./UpgradeFilePicker";
import "./upgrade.css";

/** 备份包扩展名（与后端导出产物一致） */
const BACKUP_ACCEPT = ".zip";

export default function BackupPanel() {
  const [file, setFile] = useState<File | null>(null);
  const [exportTaskId, setExportTaskId] = useState("");
  const [importTaskId, setImportTaskId] = useState("");
  const [creating, setCreating] = useState(false);

  const handleExport = async () => {
    setCreating(true);
    try {
      const res = await createExportTask();
      setExportTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建导出任务失败"));
    } finally {
      setCreating(false);
    }
  };

  const handleImport = async () => {
    if (!file) {
      message.warning("请选择要导入的 ZIP 备份文件");
      return;
    }
    setCreating(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await createImportTask(fd);
      setFile(null);
      setImportTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建导入任务失败"));
    } finally {
      setCreating(false);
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
          <Button loading={creating} onClick={handleExport}>
            导出全量数据（ZIP）
          </Button>
          <p className="upgrade-hint">
            后台打包 data/（sqlite 数据库、SSL 证书、上传文件等）与
            config/config.toml，用于跨机迁移或重装恢复；
            打包进度可在弹窗里实时查看
          </p>
        </Form.Item>
        <Form.Item label="恢复备份">
          <UpgradeFilePicker
            file={file}
            accept={BACKUP_ACCEPT}
            title="点击或拖拽备份文件到此处"
            hint="支持此前导出的 gopanel-data-*.zip 备份包"
            disabled={creating}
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
            loading={creating}
            disabled={!file}
            onClick={handleImport}
          >
            开始导入
          </Button>
        </Form.Item>
      </Form>

      <Modal
        open={!!exportTaskId}
        title="导出全量数据"
        footer={null}
        width={640}
        onCancel={() => setExportTaskId("")}
        destroyOnHidden
      >
        <TaskProgress
          taskId={exportTaskId}
          subject="导出"
          runningHint="正在后台打包，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={() => {
            downloadBackup(exportTaskId);
            message.success("导出完成，已开始下载");
          }}
          onFail={(t) => message.error(t.error_msg || "导出失败")}
        />
      </Modal>

      <Modal
        open={!!importTaskId}
        title="导入全量数据"
        footer={null}
        width={640}
        onCancel={() => setImportTaskId("")}
        destroyOnHidden
      >
        <TaskProgress
          taskId={importTaskId}
          subject="导入"
          runningHint="正在后台解压覆盖，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={() => message.success("导入完成，重启面板后生效")}
          onFail={(t) => message.error(t.error_msg || "导入失败")}
        />
      </Modal>
    </section>
  );
}
