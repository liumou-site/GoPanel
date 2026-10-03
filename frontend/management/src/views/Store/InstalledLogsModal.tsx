/** 已安装应用日志弹窗：docker compose logs 输出（带服务名前缀），支持行数选择与刷新 */
import { Button, Modal, Select, Space, Spin, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { getStoreInstalledLogs } from "@/api/store";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import "@/views/Docker/docker.css";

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

  const load = useCallback(async (id: number, n: number) => {
    setLoading(true);
    try {
      const res = await getStoreInstalledLogs(id, n);
      setLogs(res.logs || "");
    } catch (err) {
      message.error(reportError(err, "读取日志失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  // 打开或切换应用时拉取一次日志
  useEffect(() => {
    if (item) {
      setLogs("");
      load(item.id, tail);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [item?.id]);

  return (
    <Modal
      open={!!item}
      title={`应用日志 — ${item?.app_name || item?.ident || ""}`}
      width={860}
      footer={
        <Space>
          <Select
            size="small"
            style={{ width: 100 }}
            value={tail}
            options={TAIL_OPTIONS}
            onChange={(n) => {
              setTail(n);
              if (item) load(item.id, n);
            }}
          />
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => item && load(item.id, tail)}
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
      {loading && !logs ? (
        <Spin style={{ display: "block", margin: "24px auto" }} />
      ) : (
        <pre className="docker-log-viewer" style={{ maxHeight: 460 }}>
          {logs || "暂无日志（容器可能尚未创建）"}
        </pre>
      )}
    </Modal>
  );
}
