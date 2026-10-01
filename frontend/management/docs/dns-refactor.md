# 任务：DNS 解析记录模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅DNS 解析（dns）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

DNS 模块目前是 `views/manager/Dns.tsx`（222 行）+ 小写子目录 `views/manager/dns/`：

1. 页面入口未按 `views/<模块>/index.tsx` 组织；
2. 子目录内的 `DNSAccounts.tsx`（230 行）是**账号管理子页面**，
   与解析记录页混在同一目录，职责不清（账号管理应视为同模块下的子页面或独立模块）；
3. 列表数据逻辑未抽 hook。

目标：DNS 模块收敛为 `views/Dns/`，账号管理明确为同模块子页面。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Dns.tsx`（222） | `views/Dns/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/dns/DNSAccounts.tsx`（230） | `views/Dns/DNSAccounts.tsx` | 迁移（作为模块内子页面） |
| `views/manager/dns/DNSAccountForm.tsx`（185） | `views/Dns/DNSAccountForm.tsx` | 迁移 |
| `views/manager/dns/dns.css`（19） | `views/Dns/dns.css` | 迁移 |
| —（新增） | `src/hooks/useDns.ts` | **新增**：解析记录列表/分页/筛选/增删改 |
| —（新增） | `src/hooks/useDnsAccounts.ts` | **新增**：账号列表/增删改/校验（若账号子页面逻辑超限） |
| —（新增） | `views/Dns/DnsColumns.tsx` | **新增**：解析记录列定义 |
| —（新增） | `views/Dns/DnsToolbar.tsx` | **新增**：搜索/域名筛选/新增按钮 |

## 3. 拆分要点

### 3.1 `useDns.ts`

- 状态：`rows`、`loading`、`page`、`pageSize`、`total`、`keyword`、`domain`；
- 操作：`load`、`remove`、分页与筛选状态设置；账号数据由 `useDnsAccounts` 单独承接。

### 3.2 账号管理

`DNSAccounts.tsx` 保留为模块内子页面组件，由 `index.tsx` 以 Card / 弹窗形式挂载；
只搬运不改行为，若其行数逼近上限，则把表格列与表单字段拆出
（`DNSAccountColumns.tsx` / `DNSAccountFormFields.tsx`）。

## 4. 保持不变

- **路由 URL**：`#/manager/dns` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Dns` → `@/views/Dns`；
- 接口层不动：`src/api/dns.ts`、`src/api/dns_account.ts`；
- 类型层不动：`src/types/dns/**`；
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
