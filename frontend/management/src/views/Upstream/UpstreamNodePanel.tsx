/**
 * 后端节点资源管理面板：全局基础资产列表（表格 + 新增/编辑/删除/检测 + 导入导出）。
 * 节点独立于上游存在，可被多个上游绑定复用；权重不在节点上配置，
 * 由上游的绑定关系决定（见 UpstreamForm）。
 * 导入导出沿用上游的 CSV 口径：导出只含人工维护字段（自动检测/派生值
 * 如在线状态、绑定上游数不进表），导出文件可原样回灌——同名节点按文件内容
 * 覆盖，作为备份恢复与跨环境迁移手段。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Form, Input, Space, Table, Upload, message } from "antd";
import {
  DownloadOutlined,
  ExportOutlined,
  ImportOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  addUpstreamNode,
  checkUpstreamNode,
  deleteUpstreamNode,
  downloadUpstreamNodeTemplate,
  editUpstreamNode,
  exportUpstreamNodes,
  getUpstreamNodeList,
  importUpstreamNodes,
} from "@/api/upstream";
import type { UpstreamImportResult } from "@/api/upstream";
import type { UpstreamNodeItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import { appModal } from "@/utils/themeModal";
import { UpstreamNodeColumns } from "./UpstreamNodeColumns";
import UpstreamNodeFormModal from "./UpstreamNodeFormModal";
import { emptyNodeForm } from "./upstreamNodeForm";
import type { NodeFormValue } from "./upstreamNodeForm";

export default function UpstreamNodePanel() {
  const [data, setData] = useState<UpstreamNodeItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<UpstreamNodeItem | null>(null);
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const [form] = Form.useForm<NodeFormValue>();

  const load = useCallback(
    async (p = page, ps = pageSize, kw = keyword) => {
      setLoading(true);
      try {
        const res = await getUpstreamNodeList({
          page: p,
          size: ps,
          like_name: kw || undefined,
          address: kw || undefined,
        });
        setData(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载后端节点失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword],
  );

  useEffect(() => {
    load(1, pageSize, "");
    // 仅首屏加载一次，后续分页/搜索由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = () => {
    setPage(1);
    load(1, pageSize, keyword);
  };

  const openAdd = () => {
    setEditing(null);
    form.setFieldsValue(emptyNodeForm);
    setFormOpen(true);
  };

  const openEdit = (record: UpstreamNodeItem) => {
    setEditing(record);
    form.setFieldsValue({
      name: record.name,
      protocol: record.protocol || "http",
      address: record.address,
      port: record.port,
      status: record.status || "enabled",
      remark: record.remark || "",
    });
    setFormOpen(true);
  };

  const handleSubmit = async () => {
    const values = await form.validateFields();
    try {
      if (editing?.uuid) {
        await editUpstreamNode(editing.uuid, values);
        message.success("编辑成功");
      } else {
        await addUpstreamNode(values);
        message.success("新增成功");
      }
      setFormOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const handleDelete = async (record: UpstreamNodeItem) => {
    try {
      await deleteUpstreamNode(record.uuid);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败（被上游绑定时需先解除绑定）"));
    }
  };

  const handleCheck = async (record: UpstreamNodeItem) => {
    setCheckingUuid(record.uuid);
    try {
      const result = await checkUpstreamNode(record.uuid);
      if (result.online === "on") {
        message.success(`${record.name}：在线（${result.latency}ms）`);
      } else if (result.online === "off") {
        message.warning(
          `${record.name}：离线${result.error ? `（${result.error}）` : ""}`,
        );
      } else {
        message.info(
          `${record.name}：未探测${result.error ? `（${result.error}）` : ""}`,
        );
      }
      load();
    } catch (err) {
      message.error(reportError(err, "检测失败"));
    } finally {
      setCheckingUuid(null);
    }
  };

  /** 导入结果展示：全成功只提示一句，有失败行时列出逐行原因 */
  const showImportResult = (result: UpstreamImportResult) => {
    const summary = `共 ${result.total} 个节点：新增 ${result.created} 个，覆盖更新 ${result.updated} 个（同名按文件内容回灌），失败 ${result.failed.length} 行`;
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

  /** 导入 CSV（模板格式；同名节点按文件内容覆盖更新） */
  const handleImport = async (file: File) => {
    setImporting(true);
    try {
      showImportResult(await importUpstreamNodes(file));
      // 覆盖更新不改变总数，刷新当前页即可（关键字/页码保持不变）
      load(page, pageSize, keyword);
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    } finally {
      setImporting(false);
    }
  };

  /** 导出全部后端节点为 CSV */
  const handleExport = async () => {
    try {
      await exportUpstreamNodes();
    } catch (err) {
      message.error(reportError(err, "导出失败"));
    }
  };

  /** 下载导入模板 */
  const handleTemplate = async () => {
    try {
      await downloadUpstreamNodeTemplate();
    } catch (err) {
      message.error(reportError(err, "下载模板失败"));
    }
  };

  const columns = UpstreamNodeColumns({
    checkingUuid,
    onCheck: handleCheck,
    onEdit: openEdit,
    onDelete: handleDelete,
  });

  return (
    <>
      <Card style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
        <Space wrap>
          <Input
            allowClear
            placeholder="按名称/地址搜索"
            style={{ width: 220 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={search}
          />
          <Button type="primary" onClick={search}>
            搜索
          </Button>
          <Button
            icon={<ReloadOutlined />}
            onClick={() => {
              setKeyword("");
              setPage(1);
              load(1, pageSize, "");
            }}
          >
            重置
          </Button>
        </Space>
      </Card>
      <Card>
        <Space style={{ marginBottom: 12 }} wrap>
          <Button type="primary" icon={<PlusOutlined />} onClick={openAdd}>
            新增节点
          </Button>
          <Upload
            accept=".csv"
            showUploadList={false}
            maxCount={1}
            customRequest={({ file }) => handleImport(file as File)}
          >
            <Button icon={<ImportOutlined />} loading={importing}>
              导入
            </Button>
          </Upload>
          <Button icon={<ExportOutlined />} onClick={handleExport}>
            导出
          </Button>
          <Button icon={<DownloadOutlined />} onClick={handleTemplate}>
            模板
          </Button>
        </Space>
        <Table<UpstreamNodeItem>
          rowKey="uuid"
          loading={loading}
          columns={columns}
          dataSource={data}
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
      <UpstreamNodeFormModal
        open={formOpen}
        editing={editing}
        form={form}
        onSubmit={handleSubmit}
        onCancel={() => setFormOpen(false)}
      />
    </>
  );
}
