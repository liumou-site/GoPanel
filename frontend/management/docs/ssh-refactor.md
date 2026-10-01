# 任务：SSH 管理模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅SSH 管理（ssh）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

SSH 管理模块是「一页四标签」结构（页面 202 行 + `views/manager/ssh/` 五个子文件），问题在于：

1. 页面入口平铺为 `views/manager/SSH.tsx`，未按 `views/<模块>/index.tsx` 组织；
2. **3 个文件超 250 行硬约束**：`AddKeyModal.tsx` 293 行、`LoginLogTab.tsx` 256 行、
   `WhitelistTab.tsx` 250 行（临界，需留余量）；
3. 各 Tab 均自带数据逻辑，未统一到 hook 层。

目标：SSH 模块收敛为 `views/SSH/`，超限文件按规范拆分。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/SSH.tsx`（202） | `views/SSH/index.tsx` | 迁移 + 数据逻辑抽到 hook |
| `views/manager/ssh/AddKeyModal.tsx`（293） | `views/SSH/AddKeyModal.tsx` + `AddKeyFormFields.tsx` | **拆分**：表单字段抽出 |
| `views/manager/ssh/KeysTab.tsx`（207） | `views/SSH/KeysTab.tsx` | 迁移 |
| `views/manager/ssh/LoginLogTab.tsx`（256） | `views/SSH/LoginLogTab.tsx` + `LoginLogColumns.tsx` | **拆分**：列定义抽出 |
| `views/manager/ssh/RootLoginTab.tsx`（155） | `views/SSH/RootLoginTab.tsx` | 迁移 |
| `views/manager/ssh/WhitelistTab.tsx`（250） | `views/SSH/WhitelistTab.tsx` + `WhitelistColumns.tsx` | **拆分**：列定义抽出，留出行数余量 |
| `views/manager/ssh/ssh.css`（43） | `views/SSH/ssh.css` | 迁移 |
| —（新增） | `src/hooks/useSSHStatus.ts` | **新增**：SSH 运行状态与环境信息 |
| —（新增） | `src/hooks/useSSHKeys.ts` | **新增**：密钥列表与增删启停 |
| —（新增） | `src/hooks/useLoginLogs.ts` | **新增**：登录日志分页与筛选 |
| —（新增） | `src/hooks/useWhitelist.ts` | **新增**：AllowUsers / DenyUsers 读写 |

## 3. 拆分要点

### 3.1 `AddKeyModal.tsx`

- 保留 Modal、上传/粘贴公钥、提交逻辑；
- 「填写内容」区抽到 `AddKeyFormFields.tsx`（入参 `mode`：生成 / 导入）；
- `FormInstance` 由调用方（`KeysTab`）创建并传入。

### 3.2 `LoginLogTab.tsx`

- 「异常来源 / 爆破识别」等派生列定义抽到 `LoginLogColumns.tsx`；
- 分页与筛选逻辑抽到 `useLoginLogs.ts`。

### 3.3 `WhitelistTab.tsx`

- 列定义抽到 `WhitelistColumns.tsx`；
- 当前 250 行属临界值，拆分后必须明显低于上限。

## 4. 保持不变

- **路由 URL**：`#/manager/ssh` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/SSH` → `@/views/SSH`；
- 接口层不动：`src/api/ssh.ts`；
- 类型层不动：`src/types/ssh/**`；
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
