/**
 * 历史命令审计面板
 *
 * 所有命令行都会留痕（含未被拦截的），支持按关键字与拦截状态过滤。
 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import type { BastionCommandHit } from "@/types/bastion/response";
import { getCommandAudits } from "@/api/bastionCommand";
import { reportError } from "@/utils/error";
import CommandAuditTable from "./CommandAuditTable";

export default function CommandAuditPanel() {
  const [rows, setRows] = useState<BastionCommandHit[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [blocked, setBlocked] = useState<boolean | undefined>(undefined);

  const load = useCallback(
    async (p = page, ps = pageSize, kw = keyword, bl = blocked) => {
      setLoading(true);
      try {
        const res = await getCommandAudits({
          page: p,
          size: ps,
          keyword: kw,
          blocked: bl,
        });
        setRows(res.items || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载命令审计失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword, blocked],
  );

  useEffect(() => {
    void load(1);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <CommandAuditTable
      rows={rows}
      total={total}
      loading={loading}
      page={page}
      pageSize={pageSize}
      keyword={keyword}
      blocked={blocked}
      onKeywordChange={setKeyword}
      onBlockedChange={(v) => {
        setBlocked(v);
        setPage(1);
        void load(1, pageSize, keyword, v);
      }}
      onSearch={() => {
        setPage(1);
        void load(1);
      }}
      onPageChange={(p, ps) => {
        setPage(p);
        setPageSize(ps);
        void load(p, ps);
      }}
    />
  );
}
