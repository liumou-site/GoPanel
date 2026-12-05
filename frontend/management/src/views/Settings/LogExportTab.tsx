/**
 * 系统设置 — 运行日志：目录现状 + 收录清单 + 一键导出 ZIP。
 *
 * 面板跑在用户自己的机器上，日志在宿主机 /var/log/gopanel；
 * 与其让人开终端 scp，不如在这里直接打包带走（打包与脱敏都在后端完成）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { DownloadOutlined, ReloadOutlined } from "@ant-design/icons";
import { downloadLogArchive, getLogExportStatus } from "@/api/log_export";
import type {
  LogExportFile,
  LogExportStatus,
} from "@/types/manager/settings/log_export";
import { downloadBlob, formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

const columns: ColumnsType<LogExportFile> = [
  { title: "文件", dataIndex: "name", ellipsis: true, width: 240 },
  {
    title: "作用与主要记录",
    dataIndex: "description",
    ellipsis: true,
    render: (description: string) => description || "-",
  },
  {
    title: "大小",
    dataIndex: "size",
    width: 110,
    render: (size: number) => formatBytes(size),
  },
  {
    title: "最后修改",
    dataIndex: "mod_time",
    width: 180,
    render: (ts: number) => (ts ? formatDateTime(ts * 1000) : "-"),
  },
];

export default function LogExportTab() {
  const [status, setStatus] = useState<LogExportStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [exporting, setExporting] = useState(false);
  // files/excluded 可能为 null，统一在渲染入口归一化，避免各处判空
  const files = status?.files ?? [];
  const excluded = status?.excluded ?? [];

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setStatus(await getLogExportStatus());
    } catch (err) {
      message.error(reportError(err, "读取日志目录失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const doExport = async () => {
    setExporting(true);
    try {
      const blob = await downloadLogArchive();
      const stamp = new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "");
      downloadBlob(blob, `gopanel-logs-${stamp}.zip`);
      message.success("运行日志已导出");
    } catch (err) {
      message.error(reportError(err, "导出运行日志失败"));
    } finally {
      setExporting(false);
    }
  };

  return (
    <Card
      title="运行日志"
      extra={
        <Space>
          <Button
            icon={<ReloadOutlined />}
            onClick={load}
            loading={loading}
            disabled={exporting}
          >
            刷新
          </Button>
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            onClick={doExport}
            loading={exporting}
          >
            导出日志
          </Button>
        </Space>
      }
    >
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          title="导出的 ZIP 含主日志与最近若干份历史（含 db-init / upgrade / service 等专用日志）"
          description="单文件超 32MB 只保留尾部；内容已脱敏，Authorization / X-API-Key / 密码类字段替换为 ***。排查时先用响应里的 request_id 在日志中定位同一请求。"
        />
        <Descriptions column={2} size="small" bordered>
          <Descriptions.Item label="日志目录" span={2}>
            <Typography.Text copyable code>
              {status?.dir || "-"}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="主日志">
            {status?.log_file || "-"}
          </Descriptions.Item>
          <Descriptions.Item label="轮转上限">
            {status ? `${status.max_mb} MB` : "-"}
          </Descriptions.Item>
          <Descriptions.Item label="终端级别">
            <Tag>{status?.level || "-"}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="文件级别">
            <Tag>{status?.file_level || "-"}</Tag>
          </Descriptions.Item>
        </Descriptions>
        <Table
          size="small"
          rowKey="name"
          loading={loading}
          columns={columns}
          dataSource={files}
          pagination={false}
          locale={{ emptyText: "日志目录暂无文件" }}
          summary={() =>
            status ? (
              <Table.Summary.Row>
                <Table.Summary.Cell index={0}>
                  共 {files.length} 个文件
                </Table.Summary.Cell>
                <Table.Summary.Cell index={1} />
                <Table.Summary.Cell index={2}>
                  {formatBytes(status.total_size)}
                </Table.Summary.Cell>
                <Table.Summary.Cell index={3} />
              </Table.Summary.Row>
            ) : null
          }
        />
        {excluded.length > 0 && (
          <Alert
            type="warning"
            showIcon
            title="有文件未被本次导出收录"
            description={
              <ul style={{ margin: 0, paddingLeft: 18 }}>
                {excluded.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            }
          />
        )}
      </Space>
    </Card>
  );
}
