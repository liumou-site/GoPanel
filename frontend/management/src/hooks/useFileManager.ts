/**
 * 文件管理状态：目录浏览 + 选择集 + 当前路径导航
 *
 * 分层约定：本 hook 只做「数据获取 + 状态编排」，视图组件不直接调 API；
 * 所有副作用（message 提示）在视图层处理，hook 只抛错与返回数据。
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { getFileRootInfo, listFiles, type FileListQuery } from "@/api/file";
import type { FileDirView, FileEntry, FileRootInfo } from "@/types/file";

/** 目录导航状态（当前路径 + 关键字 + 排序 + 隐藏文件开关） */
export interface FileNavState {
  path: string; /** 当前目录路径 */
  keyword: string; /** 搜索关键字 */
  sortBy: string; /** 排序字段名 */
  desc: boolean; /** 是否降序排序 */
  showHidden: boolean; /** 是否显示隐藏文件 */
}

const defaultNav = (): FileNavState => ({
  path: "",
  keyword: "",
  sortBy: "name",
  desc: false,
  showHidden: false,
});

export function useFileManager(initialPath = "") {
  const [nav, setNav] = useState<FileNavState>({
    ...defaultNav(),
    path: initialPath,
  });
  const [dir, setDir] = useState<FileDirView | null>(null);
  const [root, setRoot] = useState<FileRootInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);

  const refresh = useCallback(
    async (state?: Partial<FileNavState>) => {
      const next = { ...nav, ...state };
      setNav(next);
      setLoading(true);
      try {
        const query: FileListQuery = {
          path: next.path,
          keyword: next.keyword,
          sort_by: next.sortBy,
          desc: next.desc,
          show_hidden: next.showHidden,
        };
        setDir(await listFiles(query));
      } finally {
        setLoading(false);
      }
    },
    [nav],
  );

  // 首次挂载：拉根目录信息 + 列表
  useEffect(() => {
    getFileRootInfo()
      .then(setRoot)
      .catch(() => setRoot(null));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    refresh({ path: nav.path });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nav.path]);

  /** 进入目录 */
  const enter = useCallback(
    (entry: FileEntry) => {
      setSelected([]);
      refresh({ path: entry.path });
    },
    [refresh],
  );

  /** 跳到指定相对路径（面包屑 / 上级 / 编排页跳转） */
  const jump = useCallback(
    (path: string) => {
      setSelected([]);
      refresh({ path });
    },
    [refresh],
  );

  /** 重新加载当前目录（操作完成后调用） */
  const reload = useCallback(() => refresh(), [refresh]);

  const selectedEntries = useMemo(
    () => (dir?.entries ?? []).filter((e) => selected.includes(e.path)),
    [dir, selected],
  );

  return {
    nav,
    dir,
    root,
    loading,
    selected,
    selectedEntries,
    setSelected,
    setNav,
    refresh,
    reload,
    enter,
    jump,
  };
}
