/**
 * 导入导出
 *
 * 一个页面管两件事，靠「范围」切换：
 * - 仅资产：只搬运业务资产（DNS 账号 / 证书 / 上游 / 站点 / 主机 / 数据库…），
 *   导出为 JSON，导入按 uuid 幂等 upsert，同一份包可反复导入；
 * - 全量：资产 + 数据库快照 + 配置文件打成 ZIP，导入时整库覆盖，
 *   用于跨机迁移 / 重装恢复（导入后需重启面板生效）。
 *
 * 导出与导入都创建后台任务：整库动辄几百 MB，同步请求必然超时。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  Modal,
  Radio,
  Space,
  Table,
  Tag,
  Upload,
  message,
} from "antd";
import { InboxOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import TaskProgress from "@/components/TaskProgress";
import { reportError, taskFailureMessage } from "@/utils/error";
import {
  createExportTask,
  createImportTask,
  downloadExport,
  validatePackageFile,
  type ExportScope,
} from "@/api/assetpack";
import type { AssetReport } from "@/types/assetpack/assetpack";

/** 导入包：JSON（仅资产）或 ZIP（全量），按内容识别，不限制后缀 */
const PACKAGE_ACCEPT = ".json,.zip";

export default function ImportExport() {
  const [scope, setScope] = useState<ExportScope>("assets");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [report, setReport] = useState<AssetReport | null>(null);
  const [exportTaskId, setExportTaskId] = useState("");
  const [importTaskId, setImportTaskId] = useState("");

  const handleExport = async () => {
    setBusy(true);
    try {
      const res = await createExportTask(scope);
      setExportTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建导出任务失败"));
    } finally {
      setBusy(false);
    }
  };

  const handleValidate = async () => {
    if (!file) {
      message.warning("请先选择要导入的文件");
      return;
    }
    setBusy(true);
    try {
      const r = await validatePackageFile(file);
      setReport(r);
      message.success(r.ok ? "校验通过" : "校验发现缺失引用");
    } catch (err) {
      message.error(reportError(err, "校验失败"));
    } finally {
      setBusy(false);
    }
  };

  const handleImport = async () => {
    if (!file) {
      message.warning("请先选择要导入的文件");
      return;
    }
    setBusy(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await createImportTask(fd);
      setImportTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建导入任务失败"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageTitle
        title="导入导出"
        subTitle="按范围导入导出资产，或整库迁移 / 恢复"
      />
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Card title="导出">
          <Form layout="horizontal" labelCol={{ flex: "72px" }}>
            <Form.Item label="范围">
              <Radio.Group
                value={scope}
                onChange={(e) => setScope(e.target.value as ExportScope)}
              >
                <Radio.Button value="assets">仅资产</Radio.Button>
                <Radio.Button value="full">全量</Radio.Button>
              </Radio.Group>
            </Form.Item>
            <Form.Item label="说明">
              {scope === "assets" ? (
                <Alert
                  type="info"
                  showIcon
                  title="只导出业务资产（DNS 账号 / 证书 / 上游 / 站点 / 主机 / 数据库），不含账号与系统设置。"
                />
              ) : (
                <Alert
                  type="warning"
                  showIcon
                  title="全量包含数据库快照与配置文件，导入时会整库覆盖当前面板数据，用于跨机迁移或重装恢复。"
                />
              )}
            </Form.Item>
            <Form.Item label=" ">
              <Button type="primary" loading={busy} onClick={handleExport}>
                开始导出
              </Button>
            </Form.Item>
          </Form>
        </Card>

        <Card title="导入">
          <Space orientation="vertical" size={16} style={{ width: "100%" }}>
            <Upload.Dragger
              accept={PACKAGE_ACCEPT}
              maxCount={1}
              multiple={false}
              disabled={busy}
              beforeUpload={(f) => {
                setFile(f as File);
                setReport(null);
                return false;
              }}
              onRemove={() => {
                setFile(null);
                setReport(null);
              }}
              fileList={file ? [{ uid: "-1", name: file.name }] : []}
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">
                点击或拖拽文件到此处（仅资产包 .json / 全量包 .zip）
              </p>
              <p className="ant-upload-hint">
                先「仅校验」确认引用完整，再导入；全量包导入后需重启面板生效
              </p>
            </Upload.Dragger>
            <Space>
              <Button loading={busy} disabled={!file} onClick={handleValidate}>
                仅校验
              </Button>
              <Button
                type="primary"
                loading={busy}
                disabled={!file}
                onClick={handleImport}
              >
                开始导入
              </Button>
            </Space>
          </Space>
        </Card>

        {report && <ReportCard report={report} />}
      </Space>

      <Modal
        open={!!exportTaskId}
        title="导出"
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
            downloadExport(exportTaskId);
            message.success("导出完成，已开始下载");
          }}
          onFail={(t) => message.error(taskFailureMessage(t))}
        />
      </Modal>

      <Modal
        open={!!importTaskId}
        title="导入"
        footer={null}
        width={640}
        onCancel={() => setImportTaskId("")}
        destroyOnHidden
      >
        <TaskProgress
          taskId={importTaskId}
          subject="导入"
          runningHint="正在后台导入，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={() => message.success("导入完成")}
          onFail={(t) => message.error(taskFailureMessage(t))}
        />
      </Modal>
    </div>
  );
}

/** 校验 / 导入结果：分区统计 + 缺失引用明细。 */
function ReportCard({ report }: { report: AssetReport }) {
  return (
    <Card title="结果">
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        {report.ok ? (
          <Alert
            type="success"
            showIcon
            title={`引用校验通过（范围：${report.scope === "full" ? "全量" : "仅资产"}）`}
          />
        ) : (
          <Alert
            type="error"
            showIcon
            title="引用校验未通过，存在缺失引用，导入已被阻止"
          />
        )}
        {report.restarted && (
          <Alert
            type="warning"
            showIcon
            title={`已用包内数据库快照覆盖当前库，请重启面板生效；导入前数据已备份到 ${report.backup_path}`}
          />
        )}
        <Table
          size="small"
          pagination={false}
          rowKey="key"
          dataSource={report.sections}
          columns={[
            { title: "分区", dataIndex: "key" },
            { title: "包内", dataIndex: "total", width: 80 },
            { title: "新增", dataIndex: "created", width: 80 },
            { title: "更新", dataIndex: "updated", width: 80 },
            { title: "跳过", dataIndex: "skipped", width: 80 },
          ]}
        />
        {report.issues.length > 0 && (
          <Table
            size="small"
            pagination={false}
            rowKey={(r) => `${r.section}-${r.field}-${r.uuid}`}
            dataSource={report.issues}
            columns={[
              {
                title: "分区",
                dataIndex: "section",
                render: (v: string) => <Tag>{v}</Tag>,
              },
              { title: "引用字段", dataIndex: "field" },
              { title: "缺失 UUID", dataIndex: "uuid" },
            ]}
          />
        )}
      </Space>
    </Card>
  );
}
