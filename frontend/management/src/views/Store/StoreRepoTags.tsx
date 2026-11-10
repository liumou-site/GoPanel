/**
 * 安装版本选择区块（安装向导第 1 步）：按应用项目地址自动拉取平台版本 tag。
 *
 * 取数口径与后端一致：只要应用能识别出项目地址（CNB / GitHub / Gitee）就加载，
 * 不再要求声明开源；Git tag 优先，仓库无 tag 时回落 CNB 制品库镜像 tag。
 * 默认选中最新发布的 tag（列表首位）——商店描述的 version 未及时同步时
 * （如上游已发 1.9.1 而商店仍是 1.9.0），也能直接安装最新版。
 * 拉取失败时明确回退「应用注册的版本」，只提示不阻断安装。
 */
import { useEffect, useState } from "react";
import { Alert, Select, Spin, Tag, Typography } from "antd";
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
  /** 当前选中的版本 tag（空 = 使用应用注册版本） */
  version: string;
  /** 版本变更回调（向导提交计划与安装时随请求上传） */
  onVersionChange: (tag: string) => void;
  /**
   * 当前渠道的滚动标签（开发版 dev 等）：非空时镜像 tag 固定跟随该标签，
   * 不再展示「安装版本」下拉（版本 tag 不参与镜像渲染）。
   */
  rollingTag?: string;
  /** 当前渠道展示名（滚动标签提示用） */
  channelLabel?: string;
}

export default function StoreRepoTags({
  detail,
  version,
  onVersionChange,
  rollingTag,
  channelLabel,
}: StoreRepoTagsProps) {
  const [result, setResult] = useState<StoreRepoTagsResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const supported = !!detail.tags_supported;
  const registeredVersion = detail.version || "";
  const rolling = (rollingTag || "").trim();

  useEffect(() => {
    // 滚动标签渠道（开发版）：镜像 tag 由渠道固定，版本 tag 不参与渲染
    if (rolling) {
      onVersionChange("");
      setResult(null);
      setLoading(false);
      setError("");
      return;
    }
    if (!supported) return;
    let cancelled = false;
    setLoading(true);
    setError("");
    getStoreAppTags(detail.id)
      .then((res) => {
        if (cancelled) return;
        setResult(res);
        // 默认选中最新发布的 tag（应用注册版本仅作回退选项）
        onVersionChange(res.tags[0]?.name || "");
      })
      .catch((err) => {
        if (cancelled) return;
        // 拉取失败：显式清空选择，安装时回退应用注册版本
        onVersionChange("");
        setError(reportError(err, "拉取版本列表失败"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [supported, detail.id, onVersionChange, rolling]);

  if (!supported && !rolling) return null;
  if (rolling) {
    return (
      <div style={{ marginBottom: 16 }}>
        <div className="store-form-group">
          安装版本
          <Typography.Text
            type="secondary"
            style={{ fontWeight: 400, marginLeft: 8 }}
          >
            跟随{channelLabel || "当前"}渠道的滚动标签
          </Typography.Text>
        </div>
        <Tag color="purple">{rolling}</Tag>
        <Typography.Paragraph
          type="secondary"
          style={{ fontSize: 12, marginTop: 6, marginBottom: 0 }}
        >
          该版本类型的镜像标签固定为 {rolling}（滚动更新），不随平台版本 tag
          变化；需要按发布版本安装请切换到稳定版
        </Typography.Paragraph>
      </div>
    );
  }

  const platformLabel =
    platformLabels[detail.tags_platform || result?.platform || ""] || "平台";
  // 商店描述打包的版本（对应 tag 去掉 v 前缀比较）
  const packaged = registeredVersion.toLowerCase();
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
          {result
            ? `（${result.source === "registry" ? "制品库镜像 tag" : "Git tag"}，共 ${result.tags.length} 个）`
            : ""}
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
              平台版本列表暂不可用：本次按应用注册的版本
              {registeredVersion ? `（${registeredVersion}）` : ""}
              安装，可稍后重试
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
            默认安装{platformLabel}最新发布的 tag，选哪个版本镜像 tag 就是哪个；
            应用注册版本
            {registeredVersion ? `（${registeredVersion}）` : ""}
            仅在平台列表不可用时兜底
          </Typography.Paragraph>
        </>
      ) : (
        <Typography.Text type="secondary">
          该平台暂未发布版本 tag，将使用应用注册的版本
          {registeredVersion ? `（${registeredVersion}）` : ""}
        </Typography.Text>
      )}
    </div>
  );
}
