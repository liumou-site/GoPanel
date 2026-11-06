/**
 * 开源版本选择区块（安装向导第 1 步）：按应用描述的项目地址自动拉取版本 tag，
 * 以下拉形式供用户选择安装版本，默认选中最新发布的 tag —— 商店描述的 version
 * 未及时同步时（如 dns-go 已发布 1.9.0 而商店仍是旧版本），也能直接安装最新版。
 * 拉取失败时降级为提示文本并回退商店描述版本，不阻断安装。
 */
import { useEffect, useState } from "react";
import { Alert, Select, Spin, Typography } from "antd";
import type { StoreAppItem, StoreRepoTagsResult } from "@/types/store/response";
import { getStoreAppTags } from "@/api/store";
import { reportError } from "@/utils/error";

const platformLabels: Record<string, string> = {
  github: "GitHub",
  gitee: "Gitee",
  cnb: "CNB",
};

interface StoreRepoTagsProps {
  detail: StoreAppItem;
  /** 当前选中的版本 tag（空 = 使用商店描述版本） */
  version: string;
  /** 版本变更回调（向导提交计划与安装时随请求上传） */
  onVersionChange: (tag: string) => void;
}

export default function StoreRepoTags({
  detail,
  version,
  onVersionChange,
}: StoreRepoTagsProps) {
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
        if (cancelled) return;
        setResult(res);
        // 默认选中最新发布的 tag（商店描述版本仅作回退选项）
        onVersionChange(res.tags[0]?.name || "");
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
  }, [openSource, detail.id, onVersionChange]);

  if (!openSource) return null;

  const platformLabel = platformLabels[result?.platform || ""] || "开源仓库";
  // 商店描述打包的版本（对应 tag 去掉 v 前缀比较）
  const packaged = (detail.version || "").toLowerCase();
  const isPackaged = (name: string) =>
    packaged !== "" && name.toLowerCase().replace(/^v/, "") === packaged;

  const options = (result?.tags || []).map((tag, index) => ({
    value: tag.name,
    label: `${tag.name}（${index === 0 ? "最新" : "发布版本"}${
      isPackaged(tag.name) ? "，商店版本" : ""
    }）`,
  }));

  return (
    <div style={{ marginBottom: 16 }}>
      <div className="store-form-group">
        安装版本
        <Typography.Text
          type="secondary"
          style={{ fontWeight: 400, marginLeft: 8 }}
        >
          实时获取自{platformLabel}
          {result ? `（共 ${result.tags.length} 个）` : ""}
        </Typography.Text>
      </div>
      {loading ? (
        <Spin size="small" />
      ) : error ? (
        <Alert
          type="warning"
          showIcon
          message={error}
          description={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              将回退使用商店描述的版本
              {detail.version ? `（${detail.version}）` : ""}，可稍后重试
            </Typography.Text>
          }
        />
      ) : result && result.tags.length > 0 ? (
        <>
          <Select
            showSearch
            value={version || undefined}
            style={{ maxWidth: 420 }}
            placeholder="选择安装版本"
            optionFilterProp="value"
            onChange={onVersionChange}
            options={options}
          />
          <Typography.Paragraph
            type="secondary"
            style={{ fontSize: 12, marginTop: 6, marginBottom: 0 }}
          >
            默认安装{platformLabel}最新发布的版本；商店描述版本
            {detail.version ? `（${detail.version}）` : ""}可能滞后，可按需回退
          </Typography.Paragraph>
        </>
      ) : (
        <Typography.Text type="secondary">
          该仓库暂未发布版本 tag，将使用商店描述的版本
          {detail.version ? `（${detail.version}）` : ""}
        </Typography.Text>
      )}
    </div>
  );
}
