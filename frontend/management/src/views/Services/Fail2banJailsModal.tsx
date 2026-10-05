/** Fail2ban 封禁概览弹窗：各 jail 的当前/累计封禁数与 IP 清单 */

import { useEffect, useState } from "react";
import { Empty, Modal, Table, Tag, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { getFail2banOverview } from "@/api/services";
import type { Fail2banJail } from "@/types/services/response";
import { reportError } from "@/utils/error";

interface Fail2banJailsModalProps {
  /** 弹窗是否打开 */
  open: boolean;
  /** 关闭弹窗 */
  onClose: () => void;
}

export default function Fail2banJailsModal({
  open,
  onClose,
}: Fail2banJailsModalProps) {
  const [jails, setJails] = useState<Fail2banJail[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open) {
      return;
    }
    setLoading(true);
    getFail2banOverview()
      .then((res) => {
        setJails(res.jails ?? []);
        setTotal(res.total_banned ?? 0);
      })
      .catch((e) => message.error(reportError(e, "读取 Fail2ban 封禁概览失败")))
      .finally(() => setLoading(false));
  }, [open]);

  const columns: ColumnsType<Fail2banJail> = [
    { title: "Jail", dataIndex: "name", width: 140 },
    {
      title: "当前封禁",
      dataIndex: "currently_banned",
      width: 100,
      render: (v: number) =>
        v > 0 ? <Tag color="error">{v}</Tag> : <Tag>{v}</Tag>,
    },
    { title: "累计封禁", dataIndex: "total_banned", width: 100 },
    {
      title: "封禁 IP",
      dataIndex: "banned_ips",
      render: (ips: string[]) =>
        (ips ?? []).length > 0 ? (
          <span className="pm-mono">{ips.join("，")}</span>
        ) : (
          "-"
        ),
    },
    {
      title: "监控日志",
      dataIndex: "file_list",
      ellipsis: true,
      render: (files: string[]) =>
        (files ?? []).length > 0 ? (
          <span className="pm-mono">{files.join("，")}</span>
        ) : (
          "-"
        ),
    },
  ];

  return (
    <Modal
      title={`Fail2ban 封禁概览（当前封禁 ${total}）`}
      open={open}
      onCancel={onClose}
      destroyOnHidden
      width={720}
      footer={null}
    >
      <Table<Fail2banJail>
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={jails}
        pagination={false}
        locale={{
          emptyText: <Empty description="暂无 jail（请先配置监控规则）" />,
        }}
      />
    </Modal>
  );
}
