# 任务：安全入口与跨域设置模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅安全入口（safe_entry）与跨域设置（cors）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

两个「安全」域配置页结构简单，但同样不符合目录与拆分规范：

1. 页面入口平铺为 `views/manager/SafeEntry.tsx`（196 行）、`views/manager/Cors.tsx`（211 行）；
2. 二者均为「读配置 → 表单编辑 → 保存生效」形态，表单与数据逻辑未分离；
3. 页面内联了较多说明性 JSX（提示卡片、命令片段），可抽为子组件降低耦合。

目标：两个模块分别收敛为 `views/SafeEntry/` 与 `views/Cors/`。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/SafeEntry.tsx`（196） | `views/SafeEntry/index.tsx` | **拆分**：数据逻辑抽到 hook |
| `views/manager/Cors.tsx`（211） | `views/Cors/index.tsx` | **拆分**：数据逻辑抽到 hook |
| —（新增） | `src/hooks/useSafeEntry.ts` | **新增**：安全入口配置读取 / 开启 / 关闭 / 重置 |
| —（新增） | `src/hooks/useCors.ts` | **新增**：CORS 配置读取 / 保存 / 覆盖状态 |
| —（新增） | `views/SafeEntry/SafeEntryForm.tsx` | **新增**：安全入口表单与操作区 |
| —（新增） | `views/Cors/CorsForm.tsx` | **新增**：CORS 表单字段与提交 |
| —（新增） | `views/Cors/CorsRulesFields.tsx` | **新增**：允许来源 / 方法 / 头部等规则字段（若表单超限） |

## 3. 拆分要点

### 3.1 `useSafeEntry.ts`

- 状态：`config`（是否启用、入口路径）、`loading`、`acting`；
- 操作：`load`、`enable`、`disable`、`reset`、`copy`（复制入口路径）。

### 3.2 `useCors.ts`

- 状态：`form`（当前配置）、`loading`、`saving`、`overridden`（是否被后台覆盖）；
- 操作：`load`、`save`、`reset`（回退到启动配置）。

### 3.3 表单组件

`SafeEntryForm` / `CorsForm` 只接收 props 与回调，自身不请求数据；
`FormInstance` 由对应 `index.tsx` 创建并传入。

## 4. 保持不变

- **路由 URL**：`#/manager/safe_entry`、`#/manager/cors` 均不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/SafeEntry` → `@/views/SafeEntry`，`@/views/manager/Cors` → `@/views/Cors`；
- 接口层不动：`src/api/manager/safe_entry.ts`、`src/api/manager/cors.ts`；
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
