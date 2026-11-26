# 任务：容器管理模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅容器管理（docker）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

Docker 模块为「页面 + 小写子目录」形态，子文件已基本拆开，剩余问题：

1. 页面入口平铺为 `views/manager/Docker.tsx`（44 行）；
2. `ImagesTab.tsx`（245 行）逼近 250 行上限，缺少余量；
3. 子目录文件命名未带模块前缀（`ContainersTab` / `ImagesTab` / `InfraTab`），
   与「模块内文件带模块前缀」的规范有偏差，需统一。

目标：Docker 模块收敛为 `views/Container/`，命名与行数均达标。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/manager/Docker.tsx`（44） | `views/Container/index.tsx` | 迁移（Tabs 编排） |
| `views/manager/container/ContainersTab.tsx`（208） | `views/Container/DockerContainersTab.tsx` | 迁移 + 改名 |
| `views/manager/container/ContainersToolbar.tsx`（106） | `views/Container/DockerContainersToolbar.tsx` | 迁移 + 改名 |
| `views/manager/container/ImagesTab.tsx`（245） | `views/Container/DockerImagesTab.tsx` + `DockerImagesColumns.tsx` | **拆分**：列定义抽出，留出余量 |
| `views/manager/container/InfraTab.tsx`（62） | `views/Container/DockerInfraTab.tsx` | 迁移 + 改名 |
| `views/manager/container/docker.css`（42） | `views/Container/docker.css` | 迁移 |
| —（新增） | `src/hooks/useContainerInfo.ts` | **新增**：引擎信息与统计 |
| —（新增） | `src/hooks/useContainerContainers.ts` | **新增**：容器列表/操作 |
| —（新增） | `src/hooks/useContainerImages.ts` | **新增**：镜像列表/拉取/删除 |

## 3. 拆分要点

### 3.1 `DockerImagesTab.tsx`

- 列定义抽到 `DockerImagesColumns.tsx`；
- 列表与拉取逻辑抽到 `useContainerImages.ts`。

### 3.2 命名统一

模块内文件统一带 `Docker` 前缀（`DockerContainersTab` 等），
避免与其他模块的 Tab 组件在检索时混淆；CSS 类名保持既有 `docker-` 前缀。

## 4. 保持不变

- **路由 URL**：`#/manager/container` 不变；
- 仅修改 `src/router/index.tsx` 中 lazy import 路径：`@/views/manager/Docker` → `@/views/Container`；
- 接口层不动：`src/api/container.ts`；
- 类型层不动：`src/types/container/**`；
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
