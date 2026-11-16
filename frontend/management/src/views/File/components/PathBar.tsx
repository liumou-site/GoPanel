/** 路径栏：白名单目录切换 + 分段面包屑（点击跳转）+ 完整路径展示 */
import { Breadcrumb, Dropdown, Space, Tag } from "antd";
import { DownOutlined } from "@ant-design/icons";
import type { FileRootEntry } from "@/types/file";

interface Props {
  root: string; /** 文件管理主根目录路径（必填） */
  roots: FileRootEntry[]; /** 全部白名单目录（主根 + 附加，如商店应用持久化目录；必填） */
  path: string; /** 当前目录路径（主根内相对形态，附加目录内绝对形态；必填） */
  readonly: boolean; /** 是否只读模式（必填） */
  onJump: (path: string) => void; /** 面包屑 / 目录切换跳转回调（必填） */
}

/** 是否绝对形态路径（附加白名单目录内的路径） */
function isAbs(p: string): boolean {
  return p.startsWith("/");
}

/** 命中当前路径所属的白名单目录（最长前缀优先；主根内返回 undefined） */
function matchRoot(
  path: string,
  roots: FileRootEntry[],
): FileRootEntry | undefined {
  if (!isAbs(path)) return undefined;
  return [...roots]
    .filter((r) => path === r.path || path.startsWith(`${r.path}/`))
    .sort((a, b) => b.path.length - a.path.length)[0];
}

/** 把路径拆成可点击的面包屑分段（绝对形态以所属白名单目录为首段） */
function segmentsOf(
  path: string,
  roots: FileRootEntry[],
): { label: string; path: string }[] {
  if (!path) return [];
  if (!isAbs(path)) {
    const out: { label: string; path: string }[] = [];
    let acc = "";
    for (const part of path.split("/").filter(Boolean)) {
      acc = acc ? `${acc}/${part}` : part;
      out.push({ label: part, path: acc });
    }
    return out;
  }
  const hit = matchRoot(path, roots);
  const base = hit?.path ?? "";
  const out: { label: string; path: string }[] = [];
  if (hit) {
    out.push({ label: hit.name || hit.path, path: hit.path });
  }
  let acc = base;
  for (const part of path.slice(base.length).split("/").filter(Boolean)) {
    acc = `${acc}/${part}`;
    out.push({ label: part, path: acc });
  }
  return out;
}

export default function PathBar({
  root,
  roots,
  path,
  readonly,
  onJump,
}: Props) {
  const segments = segmentsOf(path, roots);
  const multiRoot = roots.length > 1;
  const rootMenu = {
    items: roots.map((r) => ({
      key: r.path === root ? "" : r.path,
      label: `${r.name}（${r.path}）`,
    })),
    onClick: ({ key }: { key: string }) => onJump(key),
  };
  const fullPath = isAbs(path) ? path : `${root}${path ? `/${path}` : ""}`;
  return (
    <Space orientation="vertical" size={2} style={{ width: "100%" }}>
      <Breadcrumb
        items={[
          {
            title: (
              <Dropdown
                menu={rootMenu}
                disabled={!multiRoot}
                trigger={["click"]}
              >
                <a onClick={() => onJump("")} title={root}>
                  根目录
                  {multiRoot && (
                    <DownOutlined style={{ fontSize: 10, marginLeft: 4 }} />
                  )}
                </a>
              </Dropdown>
            ),
          },
          ...segments.map((seg) => ({
            title: <a onClick={() => onJump(seg.path)}>{seg.label}</a>,
          })),
        ]}
      />
      <div className="fm-toolbar-path" title={fullPath}>
        {fullPath}
        {readonly && (
          <Tag color="orange" style={{ marginLeft: 8 }}>
            只读
          </Tag>
        )}
      </div>
    </Space>
  );
}
