/**
 * 操作日志
 *
 * 记录面板上的写操作、登录链路事件（成功/失败/登出）以及访问拦截
 * （登录锁定、安全入口、未登录、白名单）。只读：审计日志可查不可改，
 * 唯一的写动作是按保留天数清理，且清理本身也会留痕。
 *
 * 不记录请求体与响应体 —— 面板接口的载荷里常有口令、私钥与 API Key。
 */
import { Alert, Button, Card, Popconfirm, Space, Table } from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type { OperationLogItem } from "@/types/manager/settings/operation_log";
import { useOperationLog } from "@/hooks/useOperationLog";
import { OperationLogColumns } from "./OperationLogColumns";
import OperationLogToolbar from "./OperationLogToolbar";

export default function ManagerOperationLog() {
  const log = useOperationLog();

  return (
    <div>
      <PageTitle title="操作日志" />
      <Card style={{ marginBottom: 16 }}>
        <Alert
          type="info"
          showIcon
          message="审计留痕范围"
          description="面板写操作（新增/修改/删除/执行）、登录成功与失败、登出、以及访问拦截（登录失败锁定、安全入口、未登录、白名单）。只记录谁、何时、从哪个 IP、做了什么、结果如何，不记录请求内容。"
        />
      </Card>
      <Card>
        <Space style={{ marginBottom: 16 }} wrap>
          <OperationLogToolbar
            meta={log.meta}
            loading={log.loading}
            onSearch={log.search}
            onReload={log.reload}
          />
          <Popconfirm
            title="清理 30 天前的日志？"
            description="更早的记录会被删除，清理动作本身会留一条审计。"
            onConfirm={() => log.clean(30)}
          >
            <Button icon={<DeleteOutlined />}>清理 30 天前</Button>
          </Popconfirm>
          <Popconfirm
            title="清空全部操作日志？"
            description="该操作不可恢复。"
            okButtonProps={{ danger: true }}
            onConfirm={() => log.clean(0, true)}
          >
            <Button danger icon={<DeleteOutlined />}>
              清空
            </Button>
          </Popconfirm>
        </Space>
        <Table<OperationLogItem>
          rowKey={(record) => record.id}
          loading={log.loading}
          columns={OperationLogColumns(log.meta)}
          dataSource={log.rows}
          pagination={{
            current: log.query.page,
            pageSize: log.query.size,
            total: log.total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: log.paginate,
          }}
          locale={{ emptyText: "暂无操作日志" }}
        />
      </Card>
    </div>
  );
}
