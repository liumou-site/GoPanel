# 任务：IP 名单（白名单 / 黑名单）模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅IP 白名单与黑名单（ip_whitelist / ip_blacklist）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

两个 IP 名单页面结构高度相似（`IpWhitelist.tsx` 167 行、`IpBlacklist.tsx` 151 行），
均为「单文件表格页」：

1. 文件平铺在 `views/manager/` 下，不符合 `views/<模块>/` 目录规范；
2. 列定义、工具栏、弹窗全部内联，无 hook 层；
3. 两者逻辑近似但各写一份，规范内不得为此新建跨模块抽象目录，
   但可在各自模块内保持一致的「Columns / Toolbar / hook」三分结构。

目标：两个页面分别收敛为 `views/IpWhitelist/` 与 `views/IpBlacklist/`。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/IpWhitelist.tsx`（167） | `views/IpWhitelist/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/IpBlacklist.tsx`（151） | `views/IpBlacklist/index.tsx` | **拆分**：数据逻辑抽到 hook |
| —（新增） | `src/hooks/useIpWhitelist.ts` | **新增**：白名单列表/分页/增删 |
| —（新增） | `src/hooks/useIpBlacklist.ts` | **新增**：黑名单列表/分页/解锁 |
| —（新增） | `views/IpWhitelist/IpWhitelistColumns.tsx` | **新增**：列定义 |
| —（新增） | `views/IpBlacklist/IpBlacklistColumns.tsx` | **新增**：列定义 |
| —（新增） | `views/IpWhitelist/IpWhitelistToolbar.tsx` | **新增**：新增/刷新工具栏 |
| —（新增） | `views/IpBlacklist/IpBlacklistToolbar.tsx` | **新增**：刷新工具栏 |

## 3. 拆分要点

### 3.1 hook 化

- `useIpWhitelist`：`rows` / `loading` / 分页、`add` / `remove`；
- `useIpBlacklist`：`rows` / `loading` / 分页、`unlock`（单个与全部）。

### 3.2 列定义与工具栏

两模块各自导出列定义工厂，入参为回调集合；
多行文本（如「添加时间 / 备注」）保持原有渲染方式。

> 白名单「空名单 = 全部放行」、黑名单「仅存内存、重启失效」的提示文案
> 属于既有行为，拆分时必须原样保留。

## 4. 保持不变

- **路由 URL**：`#/manager/ip_whitelist`、`#/manager/ip_blacklist` 均不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/IpWhitelist` → `@/views/IpWhitelist`，`@/views/manager/IpBlacklist` → `@/views/IpBlacklist`；
- 接口层不动：`src/api/manager/ip_whitelist.ts`、`src/api/manager/ip_blacklist.ts`；
- 类型层不动：`src/types/manager/**`；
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
