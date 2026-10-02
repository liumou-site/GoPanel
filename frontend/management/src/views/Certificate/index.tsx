/** SSL 证书管理页：私有 CA / 云平台（ACME）签发、手工导入、自动续签、站点引用与导出 */
import { useState } from "react";
import { Alert, Card, Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import { importCertificate } from "@/api/certificate";
import type { CertificateImportFormData } from "@/types/certificate/request";
import type { CertificateItem } from "@/types/certificate/response";
import { reportError } from "@/utils/error";
import { useCertificate } from "@/hooks/useCertificate";
import { renewCert, removeCert, exportCert } from "./CertificateActions";
import { CertificateColumns } from "./CertificateColumns";
import CertificateForm from "./CertificateForm";
import CertificateImportForm from "./CertificateImportForm";
import CertificateStats from "./CertificateStats";
import CertificateToolbar from "./CertificateToolbar";
import RenewCard from "./RenewCard";
import CACard from "./CACard";
import "./certificate.css";

export default function ManagerCertificate() {
  const cert = useCertificate();
  const [formOpen, setFormOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<CertificateItem | null>(null);

  const handleSubmit = async (data: Parameters<typeof cert.submit>[1]) => {
    try {
      await cert.submit(editRecord?.id, data);
      setFormOpen(false);
      setEditRecord(null);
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
          message={`有 ${cert.status?.expired} 张证书已过期，请及时续期（私有 CA 证书可一键续期）`}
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
            onRenew: (record) => renewCert(record, afterRowChange),
            onDelete: (record) => removeCert(record, afterRowChange),
            onExport: exportCert,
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
    </div>
  );
}
