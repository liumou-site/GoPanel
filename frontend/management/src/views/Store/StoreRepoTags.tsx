/**
 * 开源版本区块（安装向导第 1 步）：按应用描述的项目地址自动拉取版本 tag。
 * 仅 open_source = on 的应用展示；加载失败静默降级为提示文本，不阻断安装。
 */
import { useEffect, useState } from "react";
import { Alert, Space, Spin, Tag, Typography } from "antd";
import type { StoreAppItem, StoreRepoTagsResult } from "@/types/store/response";
import { getStoreAppTags } from "@/api/store";
import { reportError } from "@/utils/error";

const platformLabels: Record<string, string> = {
  github: "GitHub",
  gitee: "Gitee",
  cnb: "CNB",
};

/** 版本列表最多展示的 tag 数（其余以「共 N 个版本」汇总） */
const MAX_VISIBLE_TAGS = 12;

export default function StoreRepoTags({ detail }: { detail: StoreAppItem }) {
  const [result, setResult] = useState<StoreRepoTagsResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const openSource = detail.open_source === "on";

  useEffect(() => {
    if (!openSource) return;
    let cancelled = false;
    setLoading(true);
    setError("");
    getStoreAppTags(detail.id)
      .then((res) => {
        if (!cancelled) setResult(res);
      })
      .catch((err) => {
        if (!cancelled) setError(reportError(err, "拉取版本列表失败"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [openSource, detail.id]);

  if (!openSource) return null;

  const platformLabel = platformLabels[result?.platform || ""] || "开源仓库";
  // 商店描述打包的版本（对应 tag 去掉 v 前缀比较）
  const packaged = (detail.version || "").toLowerCase();
  const isPackaged = (name: string) =>
    packaged !== "" && name.toLowerCase().replace(/^v/, "") === packaged;

  return (
    <div style={{ marginBottom: 16 }}>
      <div className="store-form-group">
        开源版本
        <Typography.Text
          type="secondary"
          style={{ fontWeight: 400, marginLeft: 8 }}
        >
          从{platformLabel}自动获取
          {result ? `（共 ${result.tags.length} 个）` : ""}
        </Typography.Text>
      </div>
      {loading ? (
        <Spin size="small" />
      ) : error ? (
        <Alert type="warning" showIcon message={error} />
      ) : result && result.tags.length > 0 ? (
        <Space size={4} wrap>
          {result.tags.slice(0, MAX_VISIBLE_TAGS).map((tag) => (
            <Tag
              key={tag.name}
              color={isPackaged(tag.name) ? "blue" : undefined}
            >
              {tag.name}
              {isPackaged(tag.name) ? " · 商店版本" : null}
            </Tag>
          ))}
          {result.tags.length > MAX_VISIBLE_TAGS ? (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              等 {result.tags.length} 个版本
            </Typography.Text>
          ) : null}
        </Space>
      ) : (
        <Typography.Text type="secondary">
          该仓库暂未发布版本 tag
        </Typography.Text>
      )}
    </div>
  );
}
