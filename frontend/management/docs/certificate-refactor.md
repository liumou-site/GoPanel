# 任务：SSL 证书模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅SSL 证书（certificate）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

证书模块已部分拆分（`views/manager/certificate/columns.tsx`、`CertificateForm.tsx` 等），
但仍不符合规范：

1. 页面入口平铺为 `views/manager/Certificate.tsx`（**285 行，超 250 行硬约束**），
   数据逻辑（列表 / 分页 / 续签设置 / 状态）全部堆在页面组件内；
2. 子目录沿用旧的小写目录名，文件名 `columns.tsx` 无模块前缀；
3. 未抽出 `useCertificate` hook。

目标：证书模块收敛为 `views/Certificate/` 规范模块。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Certificate.tsx`（285） | `views/Certificate/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/certificate/columns.tsx`（167） | `views/Certificate/CertificateColumns.tsx` | 迁移 + 改名 |
| `views/manager/certificate/CertificateForm.tsx`（239） | `views/Certificate/CertificateForm.tsx` | 迁移 |
| `views/manager/certificate/CertificateStats.tsx`（55） | `views/Certificate/CertificateStats.tsx` | 迁移 |
| `views/manager/certificate/CertificateToolbar.tsx`（56） | `views/Certificate/CertificateToolbar.tsx` | 迁移 |
| `views/manager/certificate/RenewCard.tsx`（112） | `views/Certificate/RenewCard.tsx` | 迁移 |
| `views/manager/certificate/CACard.tsx`（47） | `views/Certificate/CACard.tsx` | 迁移 |
| `views/manager/certificate/certificate.css`（35） | `views/Certificate/certificate.css` | 迁移 |
| —（新增） | `src/hooks/useCertificate.ts` | **新增**：列表/分页/筛选/增删改/续签设置 |
| —（新增） | `views/Certificate/CertificateFormFields.tsx` | **新增**：表单字段组件（若 `CertificateForm` 拆分后仍需减负） |

## 3. 拆分要点

### 3.1 `useCertificate.ts`

- 状态：`rows`、`loading`、`page`、`pageSize`、`total`、`keyword`、`source`、
  `status`（证书状态汇总）、`renew`、`renewSaving`、`checking`；
- 操作：`load`（列表 + 状态）、`remove`、`issue` / `issueACME`、`renew`、
  `saveRenew`、`checkRenew`、`download`（证书 / CA）。

### 3.2 `CertificateForm.tsx`

保留 Modal 骨架与基础字段；`FormInstance` 由 `index.tsx` 创建并传入；
「云平台 ACME / 私有 CA」两套差异字段若使文件逼近 250 行，
抽到 `CertificateFormFields.tsx`（入参 `type` 决定渲染哪一组）。

### 3.3 `CertificateColumns.tsx`

列定义工厂 `getCertificateColumns(props)`，入参含 `onEdit` / `onDelete` / `onDownload` / `onRenew`。

## 4. 保持不变

- **路由 URL**：`#/manager/certificate` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Certificate` → `@/views/Certificate`；
- 接口层不动：`src/api/certificate.ts`；
- 类型层不动：`src/types/certificate/**`；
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
