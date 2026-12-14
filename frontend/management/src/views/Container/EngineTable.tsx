/**
 * 引擎列表：与容器列表同款 Table + 分页，逐项探测连接状态并提供快速切换。
 */
import {
  Badge,
  Button,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import { useCallback, useEffect, useMemo, useState } from "react";
import { probeContainerEngine } from "@/api/container_engine";
import type {
  ContainerEngineProbe,
  EngineCandidate,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";
import { ENGINE_LABELS } from "./engineFilterOptions";
import { useListPagination } from "./listPagination";

/** 表格行：候选 + 来源标记（用于区分本机/用户级/远程与移除入口） */
export interface EngineRow extends EngineCandidate {
  source: "本机" | "用户级" | "远程";
}

interface Props {
  rows: EngineRow[];
  currentEndpoint: string;
  onSwitch: (row: EngineRow) => void;
  onRemove: (row: EngineRow) => void;
  onEditRemote: (row: EngineRow) => void;
  onCapabilities: (row: EngineRow) => void;
  switching: string;
}

const SOURCE_COLOR: Record<EngineRow["source"], string> = {
  本机: "default",
  用户级: "purple",
  远程: "cyan",
};

export default function EngineTable({
  rows,
  currentEndpoint,
  onSwitch,
  onRemove,
  onEditRemote,
  onCapabilities,
  switching,
}: Props) {
  const [statuses, setStatuses] = useState<
    Record<string, ContainerEngineProbe>
  >({});
  const [probing, setProbing] = useState(false);
  const { pagination } = useListPagination("个引擎");

  const probeAll = useCallback(async () => {
    setProbing(true);
    const results = await Promise.allSettled(
      rows.map((row) =>
        probeContainerEngine({ kind: row.kind, endpoint: row.endpoint }),
      ),
    );
    const next: Record<string, ContainerEngineProbe> = {};
    results.forEach((result, index) => {
      if (result.status === "fulfilled") {
        next[rows[index].endpoint] = result.value;
      }
    });
    setStatuses(next);
    setProbing(false);
  }, [rows]);

  useEffect(() => {
    void probeAll();
  }, [probeAll]);

  const columns = useMemo<ColumnsType<EngineRow>>(
    () => [
      {
        title: "引擎",
        dataIndex: "label",
        width: 200,
        render: (label: string, row) => (
          <Space size={4} wrap>
            <span style={{ fontWeight: 600 }}>{label}</span>
            <Tag color={SOURCE_COLOR[row.source]}>{row.source}</Tag>
            {row.endpoint === currentEndpoint ? (
              <Tag color="green">当前</Tag>
            ) : null}
          </Space>
        ),
      },
      {
        title: "类型",
        dataIndex: "kind",
        width: 100,
        render: (kind: string) => (
          <Tag color={kind === "docker" ? "blue" : "purple"}>
            {ENGINE_LABELS[kind as keyof typeof ENGINE_LABELS] || kind}
          </Tag>
        ),
      },
      {
        title: "端点",
        dataIndex: "endpoint",
        ellipsis: true,
        render: (endpoint: string) => (
          <Typography.Text copyable style={{ fontSize: 12 }}>
            {endpoint}
          </Typography.Text>
        ),
      },
      {
        title: "归属",
        dataIndex: "owner",
        width: 160,
        render: (owner: string) =>
          owner && owner !== "root" ? owner : "root（本机）",
      },
      {
        title: "连接状态",
        key: "status",
        width: 220,
        render: (_, row) => {
          const result = statuses[row.endpoint];
          if (!result) {
            return <Typography.Text type="secondary">检测中…</Typography.Text>;
          }
          const detail = result.reachable
            ? [result.kind, result.version].filter(Boolean).join(" ")
            : result.message;
          return (
            <Tooltip title={detail}>
              <Space size={4}>
                <Badge
                  status={result.reachable ? "success" : "error"}
                  text={result.reachable ? "已连接" : "不可达"}
                />
                {result.reachable && result.version ? (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {result.version}
                  </Typography.Text>
                ) : null}
              </Space>
            </Tooltip>
          );
        },
      },
      {
        title: "操作",
        key: "actions",
        width: 260,
        fixed: "right",
        render: (_, row) => (
          <Space size={4}>
            <Button size="small" onClick={() => onCapabilities(row)}>
              能力
            </Button>
            {row.source === "远程" ? (
              <Button size="small" onClick={() => onEditRemote(row)}>
                TLS
              </Button>
            ) : null}
            <Tooltip title={row.restricted_reason}>
              <Button
                size="small"
                type={row.endpoint === currentEndpoint ? "default" : "primary"}
                disabled={Boolean(row.restricted_reason)}
                loading={switching === row.endpoint}
                onClick={() => onSwitch(row)}
              >
                切换
              </Button>
            </Tooltip>
            {row.source !== "本机" ? (
              <Button size="small" danger onClick={() => onRemove(row)}>
                移除
              </Button>
            ) : null}
          </Space>
        ),
      },
    ],
    [currentEndpoint, statuses, switching, onSwitch, onRemove, onCapabilities],
  );

  return (
    <Table<EngineRow>
      size="small"
      rowKey="endpoint"
      dataSource={rows}
      columns={columns}
      loading={probing}
      pagination={pagination(rows.length)}
      scroll={{ x: 1000 }}
      title={() => (
        <Space>
          <span>已有引擎</span>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={probing}
            onClick={() => {
              void probeAll().catch((err) =>
                message.error(reportError(err, "探测引擎失败")),
              );
            }}
          >
            重新检测
          </Button>
        </Space>
      )}
    />
  );
}
