/**
 * Docker 各标签页列表共用的分页配置。
 *
 * antd 的每页条数选择器默认只在总数超过 50 时才出现（rc-pagination 的
 * totalBoundaryShowSizeChanger），容器/镜像这类列表筛完只剩几十条时
 * 「分页设置」就整块消失，看着像被查没了。所以这里显式声明
 * showSizeChanger + pageSizeOptions，并统一受控页码与总数文案。
 */
import { useState } from "react";

/** 可选每页条数（与容器/镜像/网络/卷四个列表保持一致） */
const PAGE_SIZE_OPTIONS = [10, 20, 50, 100];

/** 默认每页条数 */
const DEFAULT_PAGE_SIZE = 20;

export function useListPagination(unit: string) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);

  /** 筛选条件变化后回到第一页：否则可能停在已被筛空的页码上 */
  const resetPage = () => setPage(1);

  /** 按当前行数生成 Table 的 pagination 配置 */
  const pagination = (total: number) => ({
    // 行数变少时页码自动收回最后一页，不把用户留在空页
    current: Math.min(page, Math.max(1, Math.ceil(total / pageSize))),
    pageSize,
    showSizeChanger: true,
    pageSizeOptions: PAGE_SIZE_OPTIONS,
    showTotal: (t: number) => `共 ${t} ${unit}`,
    onChange: (p: number, s: number) => {
      setPage(p);
      setPageSize(s);
    },
  });

  return { resetPage, pagination };
}
