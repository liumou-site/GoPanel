/** 端口转发标签页（socat 引擎）：状态提示 + 分页列表 + 新增/启停/删除 */
import { useState } from "react";
import { Alert, Table } from "antd";
import type { ColumnsType } from "antd/es/table";
import { useForwards } from "@/hooks/useForwards";
import type { PortForward } from "@/types/firewall/response";
import ForwardFormModal from "./ForwardFormModal";
import ForwardsToolbar from "./ForwardsToolbar";
import { buildForwardColumns } from "./ForwardsColumns";

interface Props {
  /** 是否综合视图（全部节点） */
  isAll?: boolean;
  /** 可选受管节点（综合视图节点筛选与新增目标节点用） */
  nodes?: { uuid: string; name: string }[];
}

export default function ForwardsTab({ isAll, nodes }: Props) {
  const fwd = useForwards();
  const [open, setOpen] = useState(false);
  const fstatus = fwd.status;

  const columns: ColumnsType<PortForward> = buildForwardColumns({
    onDelete: (record) => void fwd.remove(record),
    onOperate: (record, checked) => void fwd.operate(record, checked),
    showNode: isAll,
  });

  return (
    <div>
      {fstatus && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type={fstatus.available ? "info" : "error"}
          message={
            fstatus.available
              ? `转发引擎：${fstatus.engine}　重启恢复：${
                  fstatus.systemd_present
                    ? "systemd unit（机器重启自动恢复）"
                    : "面板托管（面板重启时重拉）"
                }${isAll ? "（主节点状态）" : ""}`
              : "未检测到 socat"
          }
          description={
            fstatus.available
              ? `${fstatus.message}${
                  fwd.errorRows.length > 0
                    ? `；${fwd.errorRows.length} 条规则启动异常`
                    : ""
                }${isAll ? "；综合视图下各节点独立，新增时按所选节点校验" : ""}`
              : fstatus.message
          }
          style={{ marginBottom: 12 }}
        />
      )}
      {fwd.errorRows.length > 0 && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type="warning"
          message="部分转发规则启动异常"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {fwd.errorRows.slice(0, 5).map((r) => (
                <li key={`${r.node_uuid || ""}|${r.id}`}>
                  {isAll && r.node_name ? `[${r.node_name}] ` : ""}
                  {r.protocol.toUpperCase()} {r.src_port} → {r.dst_ip}:
                  {r.dst_port}：{r.last_error}
                </li>
              ))}
            </ul>
          }
          style={{ marginBottom: 12 }}
        />
      )}
      {isAll && fwd.failedNodes > 0 && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type="warning"
          message={`有 ${fwd.failedNodes} 个节点的转发规则拉取失败`}
          description="失败节点多为面板无法反代或未安装 socat，其规则未纳入本次汇总"
        />
      )}
      <ForwardsToolbar
        onRefresh={() => void fwd.refresh()}
        onCreate={() => setOpen(true)}
        // 综合视图允许新增（按弹窗内所选节点校验），单节点要求本机 socat 可用
        createDisabled={!isAll && !fstatus?.available}
        isAll={isAll}
        nodes={nodes}
        nodeFilter={fwd.nodeFilter}
        onNodeFilterChange={fwd.changeNodeFilter}
      />
      <Table<PortForward>
        rowKey={(r) => `${r.node_uuid || ""}|${r.id}`}
        loading={fwd.loading}
        columns={columns}
        dataSource={fwd.rows}
        pagination={{
          current: fwd.page,
          pageSize: fwd.pageSize,
          total: fwd.total,
          showSizeChanger: true,
          showTotal: (t) => `共 ${t} 条`,
          onChange: fwd.changePage,
        }}
        scroll={{ x: isAll ? 1340 : 1210 }}
        locale={{
          emptyText: "暂无转发规则，点击「新增转发」添加",
        }}
      />
      <ForwardFormModal
        open={open}
        isAll={isAll}
        nodes={nodes}
        defaultNode={fwd.nodeFilter}
        onCancel={() => setOpen(false)}
        onSuccess={() => {
          setOpen(false);
          void fwd.reload();
        }}
      />
    </div>
  );
}
