/** 上游资产管理列表（上游负载均衡组 + 后端节点资源两个页签） */
import { useState } from "react";
import { Button, Card, Space, Table, message, Tabs } from "antd";
import { PlusOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type { UpstreamItem } from "@/types/manager/network/response";
import type { UpstreamImportResult } from "@/api/upstream";
import {
  downloadUpstreamTemplate,
  exportUpstreams,
  importUpstreams,
} from "@/api/upstream";
import { reportError } from "@/utils/error";
import { appModal } from "@/utils/themeModal";
import { useUpstream, type UpstreamSubmitData } from "@/hooks/useUpstream";
import { UpstreamColumns } from "./UpstreamColumns";
import UpstreamToolbar from "./UpstreamToolbar";
import UpstreamForm from "./UpstreamForm";
import UpstreamNodePanel from "./UpstreamNodePanel";

export default function ManagerUpstream() {
  const upstream = useUpstream();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<UpstreamItem | null>(null);
  const [importing, setImporting] = useState(false);

  /** 展示导入结果（含失败明细表格） */
  const showImportResult = (result: UpstreamImportResult) => {
    const summary = `共 ${result.total} 组：成功创建 ${result.created} 组，跳过 ${result.skipped} 组（同名已存在），失败 ${result.failed.length} 行`;
    if (result.failed.length === 0) {
      message.success(summary);
      return;
    }
    appModal().warning({
      title: "导入完成（部分失败）",
      width: 560,
      content: (
        <div>
          <p>{summary}</p>
          <ul style={{ maxHeight: 220, overflow: "auto", paddingLeft: 18 }}>
            {result.failed.map((f) => (
              <li key={`${f.row}-${f.reason}`}>
                第 {f.row} 行：{f.reason}
              </li>
            ))}
          </ul>
        </div>
      ),
    });
  };

  /** 导入 CSV（模板格式；同名上游已存在整组跳过） */
  const handleImport = async (file: File) => {
    setImporting(true);
    try {
      const result = await importUpstreams(file);
      showImportResult(result);
      upstream.search();
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    } finally {
      setImporting(false);
    }
  };

  /** 导出全部上游为 CSV */
  const handleExport = async () => {
    try {
      await exportUpstreams();
    } catch (err) {
      message.error(reportError(err, "导出失败"));
    }
  };

  /** 下载导入模板 */
  const handleTemplate = async () => {
    try {
      await downloadUpstreamTemplate();
    } catch (err) {
      message.error(reportError(err, "下载模板失败"));
    }
  };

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
      await upstream.submit(editRecord?.uuid, formData);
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
          </Space>
        }
      />
      <Tabs
        defaultActiveKey="upstreams"
        items={[
          {
            key: "upstreams",
            label: "上游",
            children: (
              <>
                <UpstreamToolbar
                  filters={upstream.filters}
                  onChange={upstream.setFilters}
                  onSearch={upstream.search}
                  onReset={upstream.reset}
                  onImport={handleImport}
                  onExport={handleExport}
                  onTemplate={handleTemplate}
                  importing={importing}
                />
                <Card>
                  <div style={{ marginBottom: 12 }}>
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={handleAdd}
                    >
                      新增上游
                    </Button>
                  </div>
                  <Table<UpstreamItem>
                    rowKey="uuid"
                    loading={upstream.loading}
                    columns={UpstreamColumns({
                      onEdit: handleEdit,
                      onDelete: upstream.remove,
                      onCheck: upstream.checkOne,
                      checkingUuid: upstream.checkingUuid,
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
              </>
            ),
          },
          {
            key: "nodes",
            label: "后端节点",
            children: <UpstreamNodePanel />,
          },
        ]}
      />
      <UpstreamForm
        open={formOpen}
        record={editRecord}
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
    </div>
  );
}
