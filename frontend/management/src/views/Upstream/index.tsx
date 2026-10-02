/** 上游资产管理列表 */
import { useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import { PlusOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type { UpstreamItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import { useUpstream, type UpstreamSubmitData } from "@/hooks/useUpstream";
import { UpstreamColumns } from "./UpstreamColumns";
import UpstreamToolbar from "./UpstreamToolbar";
import UpstreamForm from "./UpstreamForm";

export default function ManagerUpstream() {
  const upstream = useUpstream();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<UpstreamItem | null>(null);

  const handleAdd = () => {
    setEditRecord(null);
    setFormOpen(true);
  };

  const handleEdit = (record: UpstreamItem) => {
    setEditRecord(record);
    setFormOpen(true);
  };

  const handleSubmit = async (formData: UpstreamSubmitData) => {
    try {
      await upstream.submit(editRecord?.id, formData);
      setFormOpen(false);
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  return (
    <div>
      <PageTitle
        title="上游管理"
        extra={
          <Space>
            <Button
              icon={<SafetyCertificateOutlined />}
              loading={upstream.checking}
              onClick={upstream.checkAll}
            >
              全量检测
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
              新增上游
            </Button>
          </Space>
        }
      />
      <UpstreamToolbar
        filters={upstream.filters}
        onChange={upstream.setFilters}
        onSearch={upstream.search}
        onReset={upstream.reset}
      />
      <Card>
        <Table<UpstreamItem>
          rowKey="id"
          loading={upstream.loading}
          columns={UpstreamColumns({
            onEdit: handleEdit,
            onDelete: upstream.remove,
            onCheck: upstream.checkOne,
            checkingId: upstream.checkingId,
          })}
          dataSource={upstream.data}
          pagination={{
            current: upstream.page,
            pageSize: upstream.pageSize,
            total: upstream.total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: upstream.changePage,
          }}
        />
      </Card>
      <UpstreamForm
        open={formOpen}
        record={editRecord}
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
    </div>
  );
}
