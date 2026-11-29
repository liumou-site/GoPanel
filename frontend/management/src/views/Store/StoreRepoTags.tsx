/**
 * 安装版本选择区块（安装向导第 1 步）：按部署类型展示平台版本 tag。
 *
 * 取数口径与后端严格一致：容器应用只列镜像仓库实际存在的 tag，绝不拿源码
 * 仓库 Git tag 冒充；二进制应用才按项目地址取 GitHub / Gitee / CNB 的 Git tag。
 * 安装版本即镜像标签：历史描述里独立的
 * 「镜像标签」参数由后端覆盖为所选版本，此处不再出现第二个下拉。
 *
 * 数据来自服务端每日同步的本地快照（store_app_tag）：进页面不再每次请求远端，
 * 标题旁展示「最后更新」时间；快照过期时后端返回旧列表并在后台刷新。
 * 「刷新版本」是同步重新取数并更新快照，镜像源切换或网络恢复后用它。
 * 默认选中最新的镜像/版本 tag（列表首位）；拉取失败时明确回退
 * 「应用注册的版本」，只提示不阻断安装。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, AutoComplete, Button, Form, Spin, Tag, Typography } from "antd";
import type { FormInstance } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type { StoreAppItem, StoreRepoTagsResult } from "@/types/store/response";
import { getStoreAppTags } from "@/api/store";
import { reportError } from "@/utils/error";
import { formatRelativeTime } from "@/utils/format";
import { useStoreImageSource } from "./storeImageSource";

const platformLabels: Record<string, string> = {
  github: "GitHub",
  gitee: "Gitee",
  cnb: "CNB",
};

interface StoreRepoTagsProps {
  /** 应用 ID（解析当前镜像源用） */
  appId: number;
  /** 当前渠道（解析当前镜像源用） */
  channel: string;
  /** 安装参数表单（镜像源等参数参与地址渲染） */
  form: FormInstance;
  detail: StoreAppItem;
  /** 当前选中的版本 tag（空 = 使用应用注册版本） */
  version: string;
  /** 版本变更回调（向导提交计划与安装时随请求上传） */
  onVersionChange: (tag: string) => void;
  /** 本次部署类型（docker / binary）：多类型应用按向导所选切换版本来源 */
  installType?: string;
  /**
   * 当前渠道的滚动标签（开发版 dev 等）：非空时镜像 tag 固定跟随该标签，
   * 不再展示「安装版本」下拉（版本 tag 不参与镜像渲染）。
   */
  rollingTag?: string;
  /** 当前渠道展示名（滚动标签提示用） */
  channelLabel?: string;
}

export default function StoreRepoTags({
  appId,
  channel,
  form,
  detail,
  version,
  onVersionChange,
  installType,
  rollingTag,
  channelLabel,
}: StoreRepoTagsProps) {
  const [result, setResult] = useState<StoreRepoTagsResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const supported = !!detail.tags_supported;
  const registeredVersion = detail.version || "";
  const rolling = (rollingTag || "").trim();
  // 二进制部署取源码 Git tag（带 v），与 Docker 镜像 tag 来源不同
  const isBinary = (installType || detail.type || "docker") === "binary";

  // 手动刷新时保留仍然有效的已选版本；用 ref 读取，避免把 version 放进请求依赖
  const versionRef = useRef(version);
  versionRef.current = version;
  // 表单值（镜像源等参数）变化时重新解析实际镜像，换了源就重新拉 tag
  const values = Form.useWatch([], form);
  const watchKey = JSON.stringify(values || {});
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
      // 二进制部署不解析镜像源：image 参数只适用于 Docker 渠道
      getStoreAppTags(
        detail.id,
        force,
        isBinary ? "" : imageRef.current,
        installType || "",
      )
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
    [supported, detail.id, onVersionChange, rolling, isBinary, installType],
  );

  const { imageRef, refresh } = useStoreImageSource({
    appId,
    channel,
    form,
    versionRef,
    watchKey,
    enabled: supported && !rolling && !isBinary,
    onSourceChange: () => load(false),
  });

  // 滚动标签 / 不支持版本列表 / 二进制部署：无需解析镜像源，直接走 load
  // （滚动渠道会清理选择；二进制取源码 Git tag，不依赖镜像源解析回调）
  useEffect(() => {
    if (supported && !rolling && !isBinary) return;
    load(false);
  }, [load, supported, rolling, isBinary]);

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

  const options = (result?.tags || []).map((tag, index) => {
    const isLatest = tag.name.toLowerCase() === "latest";
    const role = isLatest ? "latest 标签" : index === 0 ? "最新" : "发布版本";
    return {
      value: tag.name,
      label: `${tag.name}（${role}${
        isPackaged(tag.name) ? "，商店版本" : ""
      }）`,
    };
  });
  const hint = error || result?.warning || "";
  const emptyHint =
    !hint && result && result.tags.length === 0
      ? "平台暂未返回版本 tag，可直接输入自定义 tag"
      : "";
  // 最后同步时间：本地快照的时间（0/缺省 = 本次实时取数或从未成功）
  const updatedLabel = result?.updated_at
    ? formatRelativeTime(result.updated_at)
    : "";

  return (
    <div style={{ marginBottom: 16 }}>
      <div className="store-form-group">
        安装版本
        <Typography.Text
          type="secondary"
          style={{ fontWeight: 400, marginLeft: 8 }}
        >
          获取自{platformLabel}
          {result && result.tags.length > 0
            ? `（${result.source === "registry" ? "镜像仓库实际 tag" : "项目 Git tag"}，共 ${result.tags.length} 个`
            : ""}
          {result && result.tags.length > 0 && updatedLabel
            ? `，最后更新 ${updatedLabel}）`
            : result && result.tags.length > 0
              ? "）"
              : ""}
        </Typography.Text>
        <Button
          type="link"
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={async () => {
            // 二进制部署不依赖镜像源，无需重新解析镜像地址
            if (!isBinary) await refresh();
            load(true);
          }}
          style={{ marginLeft: 8 }}
          title="立即重新获取版本列表并更新本地快照（切换镜像源或列表过期时用）"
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
            filterOption={(input, option) => {
              const query = input.trim().toLowerCase();
              // AutoComplete 会把已选值当成搜索词，导致下拉只剩选中项；
              // 输入框仍是已选版本时视为未输入，展示全部选项
              if (query === (version || "").toLowerCase()) return true;
              return String(option?.value || "")
                .toLowerCase()
                .includes(query);
            }}
          />
          <Typography.Paragraph
            type="secondary"
            style={{ fontSize: 12, marginTop: 6, marginBottom: 0 }}
          >
            安装版本就是镜像标签：选哪个 tag 就拉哪个镜像
            {result?.source === "registry"
              ? "，列表取自镜像仓库实际存在的镜像（镜像清理后 tag 会同步消失）"
              : ""}
            。版本列表每天由面板自动同步一次并保存在本地
            {updatedLabel ? `（最后更新 ${updatedLabel}）` : ""}
            ，进页面不再实时请求；需要立刻获取最新版本时点「刷新版本」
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
