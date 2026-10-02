/** SSL 证书数据逻辑：列表 / 概览 / 自动续签设置 / 签发与续期 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  checkCertificateRenew,
  downloadCACert,
  editCertificate,
  getCertificateList,
  getCertificateStatus,
  getRenewSettings,
  issueACMECertificate,
  issueCertificate,
  saveRenewSettings,
} from "@/api/certificate";
import type { CertificateFormData } from "@/types/certificate/request";
import type {
  CertificateItem,
  CertificateStatusInfo,
  RenewSettingsInfo,
} from "@/types/certificate/response";
import { reportError } from "@/utils/error";
import { downloadBlob } from "@/utils/format";

export function useCertificate() {
  const [rows, setRows] = useState<CertificateItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [keyword, setKeyword] = useState("");
  const [source, setSource] = useState("");
  const [status, setStatus] = useState<CertificateStatusInfo | null>(null);
  const [renew, setRenew] = useState<RenewSettingsInfo | null>(null);
  const [renewSaving, setRenewSaving] = useState(false);
  const [checking, setChecking] = useState(false);

  const load = useCallback(
    async (p = page, ps = pageSize, kw = keyword, src = source) => {
      setLoading(true);
      try {
        const res = await getCertificateList({
          page: p,
          size: ps,
          keyword: kw,
          source: src,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载证书列表失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword, source],
  );

  const loadStatus = useCallback(() => {
    getCertificateStatus()
      .then(setStatus)
      .catch((err) => message.error(reportError(err, "加载证书概览失败")));
  }, []);

  const loadRenew = useCallback(() => {
    getRenewSettings()
      .then(setRenew)
      .catch((err) => message.error(reportError(err, "加载自动续签设置失败")));
  }, []);

  useEffect(() => {
    load(1, 20, "", "");
    loadStatus();
    loadRenew();
    // 仅首屏加载一次，后续筛选/分页由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** 搜索 / 分页后需要同时刷新列表与概览 */
  const refresh = useCallback(
    (p = page, ps = pageSize, kw = keyword, src = source) => {
      load(p, ps, kw, src);
      loadStatus();
    },
    [load, loadStatus, page, pageSize, keyword, source],
  );

  const search = useCallback(() => {
    setPage(1);
    refresh(1, pageSize, keyword, source);
  }, [refresh, pageSize, keyword, source]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      refresh(p, ps, keyword, source);
    },
    [refresh, keyword, source],
  );

  /**
   * 签发新证书 / 更新已有证书。
   *
   * 返回值：云平台（ACME）签发改为后台任务，返回任务 ID 供页面展示进度弹窗；
   * 私有 CA 自签与编辑是毫秒级操作，同步完成并返回 undefined。
   */
  const submit = useCallback(
    async (
      editId: number | undefined,
      data: CertificateFormData & { source: string },
    ): Promise<string | undefined> => {
      if (editId) {
        await editCertificate(editId, data);
        message.success("证书已更新");
      } else if (data.source === "acme") {
        // DNS-01 需等待 DNS 生效，同步请求必然被前端超时打断：交后台任务执行，
        // 列表在任务成功回调里再刷新（此时证书才真正落库）
        const res = await issueACMECertificate(data);
        return res.task_id;
      } else {
        await issueCertificate(data);
        message.success("证书已签发");
      }
      await load();
      loadStatus();
      return undefined;
    },
    [load, loadStatus],
  );

  /** 保存自动续签设置（局部 patch，其余字段沿用当前值） */
  const saveRenew = useCallback(
    async (patch: {
      enabled?: boolean;
      before_days?: number;
      retry_enabled?: boolean;
    }) => {
      const current = renew?.settings;
      setRenewSaving(true);
      try {
        const res = await saveRenewSettings({
          enabled: (patch.enabled ?? current?.enabled ?? true) ? "on" : "off",
          before_days: patch.before_days ?? current?.before_days ?? 7,
          retry_enabled:
            (patch.retry_enabled ?? current?.retry_enabled ?? true)
              ? "on"
              : "off",
          interval_minutes: current?.interval_minutes ?? 60,
        });
        setRenew(res);
        loadStatus();
        message.success("自动续签设置已保存");
      } catch (err) {
        message.error(reportError(err, "保存失败"));
      } finally {
        setRenewSaving(false);
      }
    },
    [renew, loadStatus],
  );

  /** 立即检查并续签到期证书 */
  const checkRenew = useCallback(async () => {
    setChecking(true);
    try {
      const res = await checkCertificateRenew();
      message.success(
        res.renewed > 0
          ? `已续签 ${res.renewed} 张证书（节点：${res.label}）`
          : "检查完成，当前没有需要续签的证书",
      );
      await load();
      loadStatus();
    } catch (err) {
      message.error(reportError(err, "检查失败"));
    } finally {
      setChecking(false);
    }
  }, [load, loadStatus]);

  /** 下载私有 CA 根证书 */
  const downloadCA = useCallback(async () => {
    try {
      const blob = await downloadCACert();
      downloadBlob(blob, "gopanel-ca.crt");
    } catch (err) {
      message.error(reportError(err, "下载根证书失败"));
    }
  }, []);

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    keyword,
    source,
    status,
    renew,
    renewSaving,
    checking,
    setKeyword,
    setSource,
    search,
    changePage,
    refresh,
    submit,
    saveRenew,
    checkRenew,
    downloadCA,
  };
}
