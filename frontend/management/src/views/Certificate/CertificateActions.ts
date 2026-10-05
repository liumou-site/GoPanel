/** 证书列表行操作：续期 / 删除 / 导出（统一错误提示） */

import { message } from "antd";
import {
  deleteCertificate,
  exportCertificate,
  renewACMECertificate,
  renewCertificate,
  type CertificateExportFormat,
} from "@/api/certificate";
import type { CertificateItem } from "@/types/certificate/response";
import { reportError } from "@/utils/error";
import { downloadBlob } from "@/utils/format";

/** 列表变化后需要一并刷新的回调 */
export interface AfterChange {
  (): void;
}

/** 后台任务创建回调（云平台续期返回任务 ID，由页面展示进度） */
export interface OnRenewTask {
  (taskId: string, label: string): void;
}

/**
 * 续期证书：私有 CA 自签毫秒级完成（同步），云平台证书要等 DNS 生效（后台任务）。
 *
 * 云平台续期不再挂在前端请求上等待——同步等待必然被前端超时打断，
 * 而 CA 侧可能已经签出证书，重试还会撞 CA 速率限制。
 */
export async function renewCert(
  record: CertificateItem,
  after: AfterChange,
  onTask: OnRenewTask,
) {
  try {
    if (record.source === "acme") {
      const res = await renewACMECertificate(record.id);
      onTask(res.task_id, record.domains?.join(", ") || record.name);
      return;
    }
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

/** 导出证书：pem=合并 PEM / zip=分离文件压缩包 / pfx=PKCS#12（需密码），按格式命名下载 */
export async function exportCert(
  record: CertificateItem,
  format: CertificateExportFormat,
  password?: string,
) {
  try {
    const blob = await exportCertificate(record.id, format, password);
    downloadBlob(blob, `${record.name}.${format}`);
  } catch (err) {
    message.error(reportError(err, "导出证书失败"));
  }
}
