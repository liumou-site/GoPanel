/**
 * SSH 登录日志标签页
 *
 * 解析 /var/log/secure、/var/log/auth.log 与二进制 wtmp，
 * 展示成功/失败的登录记录（时间倒序），支持按关键字、结果与来源筛选。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Card, Table, message } from "antd";
import { getSSHLoginLogs } from "@/api/ssh";
import type { SSHLoginRecord } from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import { LoginLogColumns } from "./LoginLogColumns";
import LoginLogToolbar from "./LoginLogToolbar";
import "./ssh.css";

export default function LoginLogTab() {
  const [list, setList] = useState<SSHLoginRecord[]>([]);
  const [files, setFiles] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [success, setSuccess] = useState("");
  const [source, setSource] = useState("");
  const [days, setDays] = useState<number | undefined>(7);

  const load = useCallback(
    async (p = page, ps = pageSize) => {
      setLoading(true);
      try {
        const res = await getSSHLoginLogs({
          keyword: keyword || undefined,
          success: success || undefined,
          source: source || undefined,
          days,
          page: p,
          size: ps,
        });
        setList(res.list || []);
        setTotal(res.total || 0);
        setFiles(res.files || []);
      } catch (err) {
        message.error(reportError(err, "读取 SSH 登录日志失败"));
        setList([]);
        setTotal(0);
      } finally {
        setLoading(false);
      }
    },
    [keyword, success, source, days, page, pageSize],
  );

  useEffect(() => {
    load(1, pageSize);
    // 筛选条件（success/source/days/分页大小）变化时回到第一页重新查询
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [success, source, days, pageSize]);

  return (
    <div>
      {files.length === 0 && !loading && (
        <Alert
          type="info"
          showIcon
          className="ssh-alert"
          message="未读取到 SSH 日志文件"
          description="容器部署请挂载宿主机 /var/log（如 -v /var/log:/host/var/log:ro）并设置 NGING_HOST_ROOT=/host；部分系统需要 root 权限才能读取 auth.log。"
        />
      )}
      <Card size="small" className="ssh-tabs-card">
        <LoginLogToolbar
          keyword={keyword}
          success={success}
          source={source}
          days={days}
          loading={loading}
          files={files}
          onKeywordChange={setKeyword}
          onSuccessChange={(v) => {
            setSuccess(v);
            setPage(1);
          }}
          onSourceChange={(v) => {
            setSource(v);
            setPage(1);
          }}
          onDaysChange={(v) => {
            setDays(v);
            setPage(1);
          }}
          onSearch={() => {
            setPage(1);
            load(1, pageSize);
          }}
          onRefresh={() => load()}
        />
        <Table<SSHLoginRecord>
          rowKey={(record) =>
            `${record.time}-${record.user}-${record.ip}-${record.pid}-${record.session_id}`
          }
          size="small"
          loading={loading}
          columns={LoginLogColumns}
          dataSource={list}
          scroll={{ x: 1000 }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: (p, ps) => {
              setPage(p);
              setPageSize(ps);
              load(p, ps);
            },
          }}
        />
      </Card>
    </div>
  );
}
