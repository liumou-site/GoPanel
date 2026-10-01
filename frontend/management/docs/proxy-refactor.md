# 任务：反向代理模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅反向代理（proxy）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

反向代理相关文件分散且命名不统一：

1. 页面入口平铺为 `views/manager/ReverseProxy.tsx`（191 行），列定义单独叫
   `ReverseProxyColumns.tsx`（103 行），文件名前缀与目录名不一致；
2. `ProxyForm.tsx`（213 行）与 `ProxyDetail.tsx`（90）、`ProxyUpstreamBinder.tsx`（117）
   平铺在 `views/manager/` 根目录，未归入模块目录；
3. 列表数据逻辑（分页、筛选、增删改、上下线）未抽 hook。

目标：反向代理统一收敛到 `views/ReverseProxy/` 模块目录。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/ReverseProxy.tsx`（191） | `views/ReverseProxy/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/ReverseProxyColumns.tsx`（103） | `views/ReverseProxy/ReverseProxyColumns.tsx` | 迁移（保持文件名前缀与目录一致） |
| `views/manager/ProxyForm.tsx`（213） | `views/ReverseProxy/ProxyForm.tsx` | 迁移 |
| `views/manager/ProxyDetail.tsx`（90） | `views/ReverseProxy/ProxyDetail.tsx` | 迁移 |
| `views/manager/ProxyUpstreamBinder.tsx`（117） | `views/ReverseProxy/ProxyUpstreamBinder.tsx` | 迁移 |
| —（新增） | `src/hooks/useReverseProxy.ts` | **新增**：列表/分页/筛选/增删改/启停 |
| —（新增） | `views/ReverseProxy/ReverseProxyToolbar.tsx` | **新增**：搜索框与新增/刷新按钮 |
| —（新增） | `views/ReverseProxy/reverseProxy.css` | **新增**：仅当存在模块私有样式时创建 |

## 3. 拆分要点

### 3.1 `useReverseProxy.ts`

- 状态：`rows`、`loading`、`page`、`pageSize`、`total`、`keyword`；
- 操作：`load`（代理列表）、`remove`（删除）、`toggle`（启用/停用）、分页与筛选状态设置；
- `index.tsx` 仅保留弹窗开关（表单 / 详情 / 绑定器）与回调串联。

### 3.2 `ProxyForm.tsx` 拆分（若超 250 行）

按规范优先级，把「绑定上游行」区块保留为 `ProxyUpstreamBinder.tsx`（已独立），
表单字段本身留在 `ProxyForm.tsx`；`FormInstance` 由 `index.tsx` 创建并传入。

### 3.3 `ReverseProxyColumns.tsx`

保留列定义工厂函数，入参为回调集合；「详情 / 编辑 / 删除 / 启停」按钮不做内联状态。

## 4. 保持不变

- **路由 URL**：`#/manager/proxy` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/ReverseProxy` → `@/views/ReverseProxy`；
- 接口层不动：`src/api/manager/proxy.ts`；
- 类型层不动：`src/types/manager/network/**`；
- 组件行为、文案、交互、样式规则一律不变。


## 5. 验收标准

- [ ] 模块目录符合规范：`views/<模块>/` PascalCase + `index.tsx` 入口，模块内文件带模块前缀；
- [ ] `find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'` **无输出**；
- [ ] `npm run typecheck` 通过、`npm run lint` 零告警；
- [ ] 旧文件与旧目录全部删除，全局无残留引用（`grep -rn "旧路径" src` 无结果）；
- [ ] 路由 URL 不变，页面功能、文案、交互、样式经验证无变化。


## 6. 执行步骤

1. 新建/调整目标模块目录，先搬运无需改动的文件（纯迁移）；
2. 新增 `use<模块>.ts` hook，把数据逻辑从页面组件搬出；
3. 抽出 Columns / Toolbar / FormFields 等子组件，把超限文件压到 250 行以内；
4. 修改 `src/router/index.tsx` 中的 lazy import 路径；
5. 删除旧文件与旧目录；
6. `npm run typecheck` + `npm run lint` + 行数检查 + 残留引用搜索，闭环验收。

> 闭环口径同 [bastion-refactor.md 第 6 节](./bastion-refactor.md#6-执行步骤)：
> 先迁移可直接搬运的文件 → 再做拆分 → 最后改 import 路径、删旧文件、
> 跑 typecheck + 行数检查 + 全局残留引用搜索。
