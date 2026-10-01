/** 文件类型图标与名称展示（目录 / 压缩包 / 文本 / 二进制 / 链接） */
import {
  FileExcelOutlined,
  FileImageOutlined,
  FileMarkdownOutlined,
  FileOutlined,
  FileTextOutlined,
  FileZipOutlined,
  FolderFilled,
  LinkOutlined,
} from "@ant-design/icons";
import type { FileEntry } from "@/types/file";

/** 按扩展名选择文件图标（对齐 1Panel 的图标分组） */
function iconOf(entry: FileEntry) {
  if (entry.kind === "dir")
    return <FolderFilled style={{ color: "#f7b500" }} />;
  if (entry.is_symlink) return <LinkOutlined />;
  if (entry.is_archive) return <FileZipOutlined />;
  const name = entry.name.toLowerCase();
  if (/\.(png|jpe?g|gif|webp|ico|bmp|svg)$/.test(name))
    return <FileImageOutlined />;
  if (/\.(md|markdown)$/.test(name)) return <FileMarkdownOutlined />;
  if (/\.(csv|xlsx?|ods)$/.test(name)) return <FileExcelOutlined />;
  if (entry.is_text) return <FileTextOutlined />;
  return <FileOutlined />;
}

interface Props {
  entry: FileEntry; /** 文件条目（必填） */
  onClick?: (entry: FileEntry) => void; /** 点击回调（可选） */
}

/** 表格首列：图标 + 名称 */
export default function FileName({ entry, onClick }: Props) {
  const className = [
    "fm-name-cell",
    entry.kind === "dir" ? "is-dir" : "",
    entry.is_readonly ? "is-readonly" : "",
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <span className={className} onClick={() => onClick?.(entry)}>
      {iconOf(entry)}
      <span>{entry.name}</span>
    </span>
  );
}
