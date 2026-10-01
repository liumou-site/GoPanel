/** 路径栏：根目录 + 分段面包屑（点击跳转）+ 绝对路径展示 */
import { Breadcrumb, Space, Tag } from "antd";

interface Props {
  root: string; /** 文件管理根目录路径（必填） */
  path: string; /** 当前目录相对路径（必填） */
  readonly: boolean; /** 是否只读模式（必填） */
  onJump: (path: string) => void; /** 面包屑跳转回调（必填） */
}

/** 把相对路径拆成可点击的面包屑分段 */
function segmentsOf(path: string): { label: string; path: string }[] {
  if (!path) return [];
  const parts = path.split("/").filter(Boolean);
  const out: { label: string; path: string }[] = [];
  let acc = "";
  for (const part of parts) {
    acc = acc ? `${acc}/${part}` : part;
    out.push({ label: part, path: acc });
  }
  return out;
}

export default function PathBar({ root, path, readonly, onJump }: Props) {
  const segments = segmentsOf(path);
  return (
    <Space direction="vertical" size={2} style={{ width: "100%" }}>
      <Breadcrumb
        items={[
          {
            title: (
              <a onClick={() => onJump("")} title={root}>
                根目录
              </a>
            ),
          },
          ...segments.map((seg) => ({
            title: <a onClick={() => onJump(seg.path)}>{seg.label}</a>,
          })),
        ]}
      />
      <div className="fm-toolbar-path" title={`${root}/${path}`}>
        {root}
        {path ? `/${path}` : ""}
        {readonly && (
          <Tag color="orange" style={{ marginLeft: 8 }}>
            只读
          </Tag>
        )}
      </div>
    </Space>
  );
}
