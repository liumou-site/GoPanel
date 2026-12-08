/** 在线镜像索引：本地索引搜索 / 筛选 / 分页，并可从结果直接拉取镜像。 */
import {
  Alert,
  Button,
  Card,
  Input,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "antd";
import { SyncOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { getLXCImageIndex, syncLXCImageIndex } from "@/api/lxc_image";
import type {
  LXCIndexEntry,
  LXCIndexResponse,
  LXCPullImageOptions,
} from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";

const PAGE_SIZE = 20;

const fmtTime = (seconds: number) =>
  seconds ? new Date(seconds * 1000).toLocaleString("zh-CN") : "从未同步";

/** 在线镜像索引面板 */
export function LXCIndexPanel({
  mirror,
  onPull,
}: {
  mirror: string;
  onPull: (target: LXCPullImageOptions) => void;
}) {
  const [data, setData] = useState<LXCIndexResponse | null>(null);
  const [keyword, setKeyword] = useState("");
  const [dist, setDist] = useState<string>("");
  const [arch, setArch] = useState<string>("");
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const load = useCallback(
    async (targetPage: number) => {
      setLoading(true);
      try {
        const res = await getLXCImageIndex({
          q: keyword || undefined,
          dist: dist || undefined,
          arch: arch || undefined,
          page: targetPage,
          page_size: PAGE_SIZE,
        });
        setData(res);
      } catch (err) {
        message.error(reportError(err, "查询镜像索引失败"));
      } finally {
        setLoading(false);
      }
    },
    [keyword, dist, arch],
  );

  // 关键字输入防抖；筛选变化立即回到第一页。
  useEffect(() => {
    const timer = setTimeout(() => {
      setPage(1);
      void load(1);
    }, 400);
    return () => clearTimeout(timer);
  }, [load]);

  const sync = async () => {
    setSyncing(true);
    try {
      const res = await syncLXCImageIndex(mirror);
      message.success(`已同步 ${res.count} 条镜像索引`);
      setPage(1);
      await load(1);
    } catch (err) {
      message.error(reportError(err, "同步镜像索引失败"));
    } finally {
      setSyncing(false);
    }
  };

  const pageInfo = data?.page;

  return (
    <Card
      size="small"
      title="在线镜像索引"
      extra={
        <Space>
          <span className="text-secondary">
            {pageInfo
              ? `${pageInfo.mirror || "-"} · ${pageInfo.count} 条 · ${fmtTime(pageInfo.fetched_at)}`
              : "-"}
          </span>
          <Button
            size="small"
            icon={<SyncOutlined />}
            loading={syncing}
            onClick={() => void sync()}
          >
            同步索引
          </Button>
        </Space>
      }
      style={{ marginBottom: 12 }}
    >
      {pageInfo?.stale ? (
        <Alert
          type="warning"
          showIcon
          title="本地索引为空或超过 24 小时未更新"
          description="点击右上角“同步索引”拉取镜像站全量清单后即可搜索。"
          style={{ marginBottom: 8 }}
        />
      ) : null}
      <Space wrap style={{ marginBottom: 8 }}>
        <Input.Search
          allowClear
          placeholder="搜索发行版 / 版本 / 架构，如 debian 12、alpine"
          style={{ width: 320 }}
          onChange={(e) => setKeyword(e.target.value)}
        />
        <Select
          allowClear
          showSearch
          placeholder="发行版"
          style={{ width: 160 }}
          value={dist || undefined}
          options={(data?.facets.dists ?? []).map((v) => ({
            label: v,
            value: v,
          }))}
          onChange={(v) => setDist(v ?? "")}
        />
        <Select
          allowClear
          placeholder="架构"
          style={{ width: 120 }}
          value={arch || undefined}
          options={(data?.facets.arches ?? []).map((v) => ({
            label: v,
            value: v,
          }))}
          onChange={(v) => setArch(v ?? "")}
        />
      </Space>
      <Table<LXCIndexEntry>
        rowKey={(row) =>
          `${row.dist}/${row.release}/${row.arch}/${row.variant}`
        }
        size="small"
        loading={loading}
        dataSource={pageInfo?.items ?? []}
        pagination={{
          current: page,
          pageSize: PAGE_SIZE,
          total: pageInfo?.total ?? 0,
          showSizeChanger: false,
          onChange: (next) => {
            setPage(next);
            void load(next);
          },
        }}
        columns={[
          {
            title: "发行版",
            dataIndex: "dist",
            render: (v: string, row) => (
              <Space size={4}>
                <span>{v}</span>
                {row.variant !== "default" ? (
                  <Tag color="blue">{row.variant}</Tag>
                ) : null}
              </Space>
            ),
          },
          { title: "版本", dataIndex: "release", width: 140 },
          { title: "架构", dataIndex: "arch", width: 110 },
          {
            title: "构建号",
            dataIndex: "build",
            width: 180,
            render: (v: string) => (
              <span className="text-secondary">{v || "-"}</span>
            ),
          },
          {
            title: "操作",
            width: 100,
            render: (_, row) => (
              <Button
                type="link"
                size="small"
                onClick={() =>
                  onPull({
                    dist: row.dist,
                    release: row.release,
                    arch: row.arch,
                    variant: row.variant,
                    mirror,
                  })
                }
              >
                拉取
              </Button>
            ),
          },
        ]}
        locale={{ emptyText: "索引中暂无匹配项，可先同步索引" }}
      />
    </Card>
  );
}
