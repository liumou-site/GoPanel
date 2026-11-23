/**
 * 安装版本选择区块（安装向导第 1 步）：按部署类型拉取平台版本 tag。
 *
 * 取数口径与后端严格一致：容器应用只列镜像仓库实际存在的 tag，绝不拿源码
 * 仓库 Git tag 冒充；二进制应用才按项目地址取 GitHub / Gitee / CNB 的 Git tag。
 * 安装版本即镜像标签：历史描述里独立的
 * 「镜像标签」参数由后端覆盖为所选版本，此处不再出现第二个下拉。
 * 默认选中最新的镜像/版本 tag（列表首位）；拉取失败时明确回退
 * 「应用注册的版本」，只提示不阻断安装。
 * 提供「刷新版本」手动入口：忽略服务端 60 秒缓存重新取数，镜像源切换后
 * 或瞬时网络异常导致失败缓存时用它重试（刷新时保留仍有效的已选版本）。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, AutoComplete, Button, Spin, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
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

  // 手动刷新时保留仍然有效的已选版本；用 ref 读取，避免把 version 放进请求依赖
  const versionRef = useRef(version);
  versionRef.current = version;
  const requestSeq = useRef(0);
  const mounted = useRef(true);
  useEffect(
    () => () => {
      mounted.current = false;
    },
    [],
  );

  const load = useCallback(
    (force: boolean) => {
      // 滚动标签渠道（开发版）：镜像 tag 由渠道固定，版本 tag 不参与渲染
      if (rolling) {
        onVersionChange("");
        setResult(null);
        setLoading(false);
        setError("");
        return;
      }
      if (!supported) return;
      const seq = ++requestSeq.current;
      setLoading(true);
      setError("");
      getStoreAppTags(detail.id, force)
        .then((res) => {
          if (!mounted.current || seq !== requestSeq.current) return;
          setResult(res);
          // 手动刷新保留用户已选版本（仍在列表中），否则默认选最新发布的 tag
          const selected = versionRef.current;
          const stillValid = res.tags.some((tag) => tag.name === selected);
          onVersionChange(
            force && selected && stillValid
              ? selected
              : res.tags[0]?.name || "",
          );
        })
        .catch((err) => {
          if (!mounted.current || seq !== requestSeq.current) return;
          // 拉取失败：显式清空选择，安装时回退应用注册版本
          onVersionChange("");
          setError(reportError(err, "拉取版本列表失败"));
        })
        .finally(() => {
          if (mounted.current && seq === requestSeq.current) setLoading(false);
        });
    },
    [supported, detail.id, onVersionChange, rolling],
  );

  useEffect(() => {
    load(false);
  }, [load]);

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
  const hint = error || result?.warning || "";
  const emptyHint =
    !hint && result && result.tags.length === 0
      ? "平台暂未返回版本 tag，可直接输入自定义 tag"
      : "";

  return (
    <div style={{ marginBottom: 16 }}>
      <div className="store-form-group">
        安装版本
        <Typography.Text
          type="secondary"
          style={{ fontWeight: 400, marginLeft: 8 }}
        >
          实时获取自{platformLabel}
          {result && result.tags.length > 0
            ? `（${result.source === "registry" ? "制品库实际镜像 tag" : "项目 Git tag"}，共 ${result.tags.length} 个）`
            : ""}
        </Typography.Text>
        <Button
          type="link"
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => load(true)}
          style={{ marginLeft: 8 }}
          title="忽略缓存重新获取版本列表（切换镜像源或网络异常后可重试）"
        >
          刷新版本
        </Button>
      </div>
      {loading ? (
        <Spin size="small" />
      ) : (
        <>
          {hint || emptyHint ? (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 8 }}
              title={hint || emptyHint}
              description={
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {hint.includes("令牌")
                    ? "制品库镜像 tag 需要 CNB 访问令牌：可配置 GOPANEL_CNB_TOKEN 后重试；"
                    : ""}
                  {hint
                    ? "切换镜像源或网络恢复后，可点击「刷新版本」重新获取；"
                    : ""}
                  也可直接输入自定义 tag 安装，不再强制使用应用注册版本
                  {registeredVersion ? `（${registeredVersion}）` : ""}。
                </Typography.Text>
              }
            />
          ) : null}
          <AutoComplete
            value={version || undefined}
            options={options}
            style={{ maxWidth: 420, width: "100%" }}
            placeholder="选择版本，或直接输入自定义 tag"
            onChange={(value) => onVersionChange(value || "")}
            filterOption={(input, option) =>
              String(option?.value || "")
                .toLowerCase()
                .includes(input.toLowerCase())
            }
          />
          <Typography.Paragraph
            type="secondary"
            style={{ fontSize: 12, marginTop: 6, marginBottom: 0 }}
          >
            安装版本就是镜像标签：选哪个 tag 就拉哪个镜像
            {result?.source === "registry"
              ? "，列表取自制品库实际存在的镜像（镜像清理后 tag 会同步消失）"
              : ""}
            ；也可以手动输入列表外的自定义 tag
            {(detail.image_tag_keys || []).length > 0
              ? "，原「镜像标签」参数已自动合并，不再单独展示"
              : ""}
            。应用注册版本
            {registeredVersion ? `（${registeredVersion}）` : ""}
            仅作为未填写版本时的兜底
          </Typography.Paragraph>
        </>
      )}
    </div>
  );
}
