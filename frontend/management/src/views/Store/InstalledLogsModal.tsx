/**
 * 已安装应用日志弹窗：docker compose logs 输出（带服务名前缀），
 * 参考 1Panel 容器日志支持筛选：时间范围（since）/ 行数（tail）/
 * 时间戳 / 关键字过滤。
 */
import {
  Button,
  Checkbox,
  Input,
  Modal,
  Select,
  Space,
  Spin,
  message,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  getStoreInstalledLogs,
  STORE_LOG_SINCE_OPTIONS,
} from "@/api/storeInstalled";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import "@/views/Container/container.css";

const TAIL_OPTIONS = [100, 200, 500, 1000].map((n) => ({
  value: n,
  label: `${n} 行`,
}));

export default function InstalledLogsModal({
  item,
  onClose,
}: {
  item: StoreInstalledItem | null; /** 目标应用（null 表示弹窗关闭） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}) {
  const [logs, setLogs] = useState("");
  const [loading, setLoading] = useState(false);
  const [tail, setTail] = useState(200);
  /** 时间范围筛选（docker compose logs --since，all=全部） */
  const [since, setSince] = useState("all");
  /** 是否显示时间戳列 */
  const [timestamps, setTimestamps] = useState(false);
  /** 关键字过滤（客户端过滤已加载的行） */
  const [keyword, setKeyword] = useState("");

  const load = useCallback(
    async (id: number, n: number, s = since, t = timestamps) => {
      setLoading(true);
      try {
        const res = await getStoreInstalledLogs(id, n, s, t);
        setLogs(res.logs || "");
      } catch (err) {
        message.error(reportError(err, "读取日志失败"));
      } finally {
        setLoading(false);
      }
    },
    [since, timestamps],
  );

  // 打开或切换应用时拉取一次日志
  useEffect(() => {
    if (item) {
      setLogs("");
      setKeyword("");
      load(item.id, tail);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [item?.id]);

  /** 关键字过滤后的可见日志（无关键字时原样展示） */
  const visibleLogs = useMemo(() => {
    if (!keyword.trim()) {
      return logs;
    }
    return logs
      .split("\n")
      .filter((line) =>
        line.toLowerCase().includes(keyword.trim().toLowerCase()),
      )
      .join("\n");
  }, [logs, keyword]);

  const reload = () => {
    if (!item) return;
    setKeyword("");
    load(item.id, tail, since, timestamps);
  };

  return (
    <Modal
      open={!!item}
      title={`应用日志 — ${item?.app_name || item?.ident || ""}`}
      width={900}
      footer={
        <Space wrap>
          <Select
            size="small"
            style={{ width: 130 }}
            value={since}
            options={STORE_LOG_SINCE_OPTIONS}
            onChange={(v) => {
              setSince(v);
              if (item) load(item.id, tail, v, timestamps);
            }}
          />
          <Select
            size="small"
            style={{ width: 100 }}
            value={tail}
            options={TAIL_OPTIONS}
            onChange={(n) => {
              setTail(n);
              if (item) load(item.id, n, since, timestamps);
            }}
          />
          <Checkbox
            checked={timestamps}
            onChange={(e) => {
              setTimestamps(e.target.checked);
              if (item) load(item.id, tail, since, e.target.checked);
            }}
          >
            时间戳
          </Checkbox>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={reload}
          >
            刷新
          </Button>
          <Button size="small" onClick={onClose}>
            关闭
          </Button>
        </Space>
      }
      onCancel={onClose}
      destroyOnHidden
    >
      <Input.Search
        allowClear
        size="small"
        placeholder="关键字筛选本地日志，回车清空筛选"
        value={keyword}
        onChange={(e) => setKeyword(e.target.value)}
        onSearch={() => setKeyword("")}
        style={{ marginBottom: 8 }}
      />
      {loading && !logs ? (
        <Spin style={{ display: "block", margin: "24px auto" }} />
      ) : (
        <pre className="docker-log-viewer" style={{ maxHeight: 440 }}>
          {visibleLogs || "暂无日志（容器可能尚未创建，或筛选无匹配）"}
        </pre>
      )}
    </Modal>
  );
}
