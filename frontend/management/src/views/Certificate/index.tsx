/** SSL 证书管理页：私有 CA / 云平台（ACME）签发、手工导入、自动续签、站点引用与导出 */
import { useState } from "react";
import { Alert, Card, Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import { importCertificate } from "@/api/certificate";
import type { CertificateImportFormData } from "@/types/certificate/request";
import type { CertificateItem } from "@/types/certificate/response";
import type { TaskItem } from "@/types/task/response";
import { reportError, taskFailureMessage } from "@/utils/error";
import { useCertificate } from "@/hooks/useCertificate";
import { renewCert, removeCert, exportCert } from "./CertificateActions";
import { CertificateColumns } from "./CertificateColumns";
import CertificateExportModal from "./CertificateExportModal";
import CertificateForm from "./CertificateForm";
import CertificateImportForm from "./CertificateImportForm";
import CertificateStats from "./CertificateStats";
import CertificateTaskModal from "./CertificateTaskModal";
import CertificateToolbar from "./CertificateToolbar";
import RenewCard from "./RenewCard";
import CACard from "./CACard";
import "./certificate.css";

/** 后台任务弹窗上下文（任务 ID + 标题文案） */
interface TaskModalState {
  /** 任务 ID */
  id: string;
  /** 弹窗标题 */
  title: string;
  /** 结果文案主体：签发 / 续期 */
  subject: string;
}

export default function ManagerCertificate() {
  const cert = useCertificate();
  const [formOpen, setFormOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<CertificateItem | null>(null);
  const [exportItem, setExportItem] = useState<CertificateItem | null>(null);
  const [task, setTask] = useState<TaskModalState | null>(null);

  const handleSubmit = async (data: Parameters<typeof cert.submit>[1]) => {
    try {
      // 云平台签发返回任务 ID（后台执行），私有 CA 自签为同步完成
      const taskId = await cert.submit(editRecord?.id, data);
      setFormOpen(false);
      setEditRecord(null);
      if (taskId) {
        const label = (data.domains || []).join(", ") || data.name || "证书";
        setTask({
          id: taskId,
          title: `签发证书 [${label}]`,
          subject: "签发",
        });
      }
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const handleImport = async (data: CertificateImportFormData) => {
    try {
      await importCertificate(data);
      message.success("证书导入成功");
      setImportOpen(false);
      cert.refresh();
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    }
  };

  const afterRowChange = () => cert.refresh();

  /** 后台任务成功：证书此时才真正落库，刷新列表与概览 */
  const handleTaskSuccess = (t: TaskItem) => {
    // 成功摘要里带有效期，比固定文案更有用
    message.success(t.result || "证书任务已完成");
    cert.refresh();
  };

  /** 后台任务失败 / 取消：失败原因已在进度弹窗内展示，这里补一条提示 */
  const handleTaskFail = (t: TaskItem) => {
    message.error(taskFailureMessage(t));
  };

  return (
    <div>
      <PageTitle title="SSL 证书" />
      <CertificateStats status={cert.status} />
      <RenewCard
        renew={cert.renew}
        status={cert.status}
        renewSaving={cert.renewSaving}
        checking={cert.checking}
        onSettings={cert.saveRenew}
        onCheck={cert.checkRenew}
      />
      <CACard status={cert.status} onDownload={cert.downloadCA} />
      {(cert.status?.expired ?? 0) > 0 && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          title={`有 ${cert.status?.expired} 张证书已过期，请及时续期（私有 CA 证书可一键续期）`}
        />
      )}
      <Card size="small">
        <CertificateToolbar
          keyword={cert.keyword}
          onKeywordChange={cert.setKeyword}
          onSourceChange={cert.setSource}
          onSearch={cert.search}
          onRefresh={() => cert.refresh()}
          onAdd={() => {
            setEditRecord(null);
            setFormOpen(true);
          }}
          onImport={() => setImportOpen(true)}
        />
        <Table
          rowKey="id"
          loading={cert.loading}
          columns={CertificateColumns({
            onEdit: (record) => {
              setEditRecord(record);
              setFormOpen(true);
            },
            onRenew: (record) =>
              renewCert(record, afterRowChange, (taskId, label) =>
                setTask({
                  id: taskId,
                  title: `续期证书 [${label}]`,
                  subject: "续期",
                }),
              ),
            onDelete: (record) => removeCert(record, afterRowChange),
            onExport: setExportItem,
          })}
          dataSource={cert.rows}
          size="small"
          scroll={{ x: 1200 }}
          pagination={{
            current: cert.page,
            pageSize: cert.pageSize,
            total: cert.total,
            showTotal: (t) => `共 ${t} 条`,
            onChange: cert.changePage,
          }}
        />
      </Card>
      <CertificateImportForm
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onSubmit={handleImport}
      />
      <CertificateExportModal
        open={!!exportItem}
        record={exportItem}
        onClose={() => setExportItem(null)}
        onExport={(record, format, password) =>
          exportCert(record, format, password)
        }
      />
      <CertificateForm
        open={formOpen}
        isEdit={!!editRecord?.id}
        record={editRecord}
        onCancel={() => {
          setFormOpen(false);
          setEditRecord(null);
        }}
        onSubmit={handleSubmit}
      />
      <CertificateTaskModal
        taskId={task?.id ?? null}
        title={task?.title ?? "证书任务"}
        subject={task?.subject ?? "执行"}
        onSuccess={handleTaskSuccess}
        onFail={handleTaskFail}
        onClose={() => setTask(null)}
      />
    </div>
  );
}
