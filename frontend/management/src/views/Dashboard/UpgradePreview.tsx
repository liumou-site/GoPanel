/**
 * 升级预览（一键更新第 1 步）
 *
 * 把「这次要装的是什么、和现在差在哪、分区放不放得下」摆在用户点下载之前：
 *  1. 目标 tag 的发布内容（发布说明 + 发布时间）；
 *  2. 新旧版本对比（版本 / 标签 / 构建与发布时间 / 提交 / 体积）；
 *  3. 升级包落盘分区的剩余空间。
 *
 * 数据来自 GET /upgrade/preview：相比检查更新，它还额外探测了升级包体积并读了
 * 磁盘，所以只在打开弹窗时取一次，不进自动检查的路径。
 */
import { Alert, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  UpgradeDiskSpace,
  UpgradePreview,
  UpgradeVersionSide,
} from "@/types/upgrade/response";
import { formatBytes, formatDateTime } from "@/utils/format";

interface Props {
  preview: UpgradePreview; /** 预览数据（必填） */
}

/** 对比表中的一行 */
interface CompareRow {
  key: string;
  label: string;
  current: string;
  target: string;
}

/** 体积文案：后端用 0 表示「取不到」，不能显示成 0 B */
function sizeText(bytes?: number): string {
  return bytes && bytes > 0 ? formatBytes(bytes) : "--";
}

/** 时间文案：0 表示未知 */
function timeText(at?: number): string {
  return at ? formatDateTime(at) : "--";
}

/** 提交文案：短哈希即可，完整值对运维判断没有额外价值 */
function commitText(commit?: string): string {
  return commit ? commit.slice(0, 8) : "--";
}

/** 版本号展示：数字开头的补 v 前缀；dev 这类非版本号（开发构建）原样展示 */
function versionText(side?: UpgradeVersionSide): string {
  const version = side?.version;
  if (!version) return "--";
  return /^\d/.test(version) ? `v${version}` : version;
}

/** 版本对比表的行（两侧都取不到的项不占版面） */
function buildRows(
  current?: UpgradeVersionSide,
  target?: UpgradeVersionSide,
): CompareRow[] {
  const rows: CompareRow[] = [
    {
      key: "version",
      label: "版本",
      current: versionText(current),
      target: versionText(target),
    },
    {
      key: "tag",
      label: "发布标签",
      current: current?.tag || "本地构建",
      target: target?.tag || "--",
    },
    {
      key: "channel",
      label: "通道",
      current: current?.channel_label || "--",
      target: target?.channel_label || "--",
    },
    {
      key: "build_at",
      label: "构建时间",
      current: timeText(current?.build_at),
      target: timeText(target?.build_at),
    },
    {
      key: "published_at",
      label: "发布时间",
      current: timeText(current?.published_at),
      target: timeText(target?.published_at),
    },
    {
      key: "commit",
      label: "构建提交",
      current: commitText(current?.commit),
      target: commitText(target?.commit),
    },
    {
      key: "binary_size",
      label: "程序体积",
      current: sizeText(current?.binary_size),
      target: sizeText(target?.binary_size),
    },
    {
      key: "package_size",
      label: "升级包体积",
      current: sizeText(current?.package_size),
      target: sizeText(target?.package_size),
    },
  ];
  return rows.filter((row) => row.current !== "--" || row.target !== "--");
}

const columns: ColumnsType<CompareRow> = [
  { title: "项目", dataIndex: "label", width: 110 },
  { title: "当前", dataIndex: "current" },
  {
    title: "升级后",
    dataIndex: "target",
    render: (value: string) => (
      <Typography.Text strong>{value}</Typography.Text>
    ),
  },
];

/** 分区空间文案（剩余/需求都取不到时只报目录，不编造数字） */
function diskText(disk: UpgradeDiskSpace): string {
  const dir = disk.dir || "程序所在目录";
  const free = disk.free > 0 ? formatBytes(disk.free) : "";
  const required = disk.required > 0 ? formatBytes(disk.required) : "";
  if (free && required) {
    return `${dir} 所在分区剩余 ${free}，本次至少需要 ${required}（含 64 MB 预留）`;
  }
  if (free) {
    return `${dir} 所在分区剩余 ${free}（升级包体积未知，暂不估算需求）`;
  }
  return `${dir} 所在分区剩余空间未知，将在下载时校验`;
}

export default function UpgradePreviewPanel({ preview }: Props) {
  const { target, current, disk, info } = preview;
  const notes = info.release_notes?.trim();

  return (
    <div className="upgrade-preview">
      <div>
        <Typography.Text type="secondary">目标版本：</Typography.Text>
        <Typography.Text strong>{versionText(target)}</Typography.Text>
        {target.tag ? <Tag style={{ marginLeft: 8 }}>{target.tag}</Tag> : null}
        {target.prerelease ? (
          <Tag color="orange" style={{ marginLeft: 8 }}>
            预发布
          </Tag>
        ) : null}
        {target.channel_label ? (
          <Tag color="blue" style={{ marginLeft: 8 }}>
            {target.channel_label}
          </Tag>
        ) : null}
        {target.published_at ? (
          <Typography.Text type="secondary" style={{ marginLeft: 8 }}>
            发布于 {formatDateTime(target.published_at)}
          </Typography.Text>
        ) : null}
      </div>

      <Table<CompareRow>
        size="small"
        bordered
        pagination={false}
        columns={columns}
        dataSource={buildRows(current, target)}
        style={{ marginTop: 12 }}
      />

      <Alert
        type={disk.enough ? "info" : "warning"}
        showIcon
        style={{ marginTop: 12 }}
        title={diskText(disk)}
        description={
          disk.enough
            ? undefined
            : "空间不足时下载会直接中止，请先清理磁盘再升级"
        }
      />

      <div style={{ marginTop: 12 }}>
        <Typography.Text type="secondary">
          发布内容{target.tag ? `（${target.tag}）` : ""}
        </Typography.Text>
        <Typography.Paragraph
          style={{
            whiteSpace: "pre-wrap",
            maxHeight: 220,
            overflow: "auto",
            marginTop: 4,
            marginBottom: 0,
          }}
        >
          {notes || "该发布未填写更新说明，可到发布页面查看变更记录。"}
        </Typography.Paragraph>
      </div>
    </div>
  );
}
