/** 证书列表行操作：续期 / 删除 / 导出（统一错误提示） */

import { message } from "antd";
import {
  deleteCertificate,
  exportCertificate,
  renewCertificate,
} from "@/api/certificate";
import type { CertificateItem } from "@/types/certificate/response";
import { reportError } from "@/utils/error";
import { downloadBlob } from "@/utils/format";

/** 列表变化后需要一并刷新的回调（列表 + 概览） */
export interface AfterChange {
  (): void;
}

export async function renewCert(record: CertificateItem, after: AfterChange) {
  try {
    await renewCertificate(record.id);
    message.success("证书已续期");
    after();
  } catch (err) {
    message.error(reportError(err, "续期失败"));
  }
}

export async function removeCert(record: CertificateItem, after: AfterChange) {
  try {
    await deleteCertificate(record.id);
    message.success("删除成功");
    after();
  } catch (err) {
    message.error(reportError(err, "删除失败"));
  }
}

/** 导出证书与私钥（合并 PEM，可再导入本面板或供 Nginx 等使用） */
export async function exportCert(record: CertificateItem) {
  try {
    const blob = await exportCertificate(record.id);
    downloadBlob(blob, `${record.name}.pem`);
  } catch (err) {
    message.error(reportError(err, "导出证书失败"));
  }
}
