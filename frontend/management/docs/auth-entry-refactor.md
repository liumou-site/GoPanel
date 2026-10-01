# 任务：登录、安装向导与个人设置模块目录规范化重构

> 依据：[frontend-spec.md](./frontend-spec.md) ｜ 总览：[README.md](./README.md) ｜ 样板：[bastion-refactor.md](./bastion-refactor.md)
> 范围：**仅登录（Login）、安装向导（Setup）、修改密码（user/Password）、安全入口引导页（error/SafeEntry）**，其他模块本轮不动。
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，不改变任何功能与路由 URL。

## 1. 背景与目标

认证与入口相关页面存在 3 个超限 / 临界文件，且目录命名不统一：

1. **`views/Login/index.tsx` 302 行**、**`views/Setup/index.tsx` 275 行**，均超 250 行硬约束；
2. 登录页目录为 PascalCase + `index.tsx`（符合规范），
   但 `views/user/` 为小写、`views/captcha/` 为小写且入口为 `Default.tsx`（非 `index.tsx`）；
3. 登录与安装向导均内联了表单与校验逻辑，未抽 hook。

目标：认证相关页面统一为规范目录结构，超限文件拆分到位。

## 2. 文件迁移与拆分映射

| 现文件（行数） | 目标文件 | 处理方式 |
|---|---|---|
| `views/Login/index.tsx`（302） | `views/Login/index.tsx` + `LoginForm.tsx` + `LoginCaptcha.tsx` | **拆分**：表单与验证码区抽出 |
| `views/Setup/index.tsx`（275） | `views/Setup/index.tsx` + `SetupFormFields.tsx` | **拆分**：数据库/管理员字段抽出 |
| `views/Setup/DbFormFields.tsx`（51） | `views/Setup/SetupDbFields.tsx` | **改名**：带模块前缀 |
| `views/user/Password.tsx`（169） | `views/User/Password.tsx`（或 `views/User/index.tsx`） | 迁移 + 目录改名 PascalCase |
| `views/captcha/Default.tsx`（72） | 位置不变 | 仅当确有必要时改名为 `index.tsx`，并同步路由 import |
| `views/error/SafeEntry.tsx`（171） | 位置不变 | 仅按需微调，不动职责 |
| —（新增） | `src/hooks/useLogin.ts` | **新增**：验证码获取、登录提交、错误态 |
| —（新增） | `src/hooks/useSetup.ts` | **新增**：安装前置检查、表单提交 |
| —（新增） | `src/hooks/usePassword.ts` | **新增**：SM2 公钥获取、改密提交 |
| —（新增） | `views/Login/Login.css` | **新增**：仅当存在登录页私有样式时创建 |

## 3. 拆分要点

### 3.1 `views/Login/`

- `index.tsx` 只保留布局、路由跳转（`useNavigate` / `useSearchParams`）与子组件组合；
- 账号/密码表单与校验抽到 `LoginForm.tsx`；
- 验证码图片加载与刷新抽到 `LoginCaptcha.tsx`；
- 登录状态与提交逻辑抽到 `useLogin.ts`。

### 3.2 `views/Setup/`

- `index.tsx` 保留步骤编排与提交；
- 数据库连接、管理员账号字段抽到 `SetupFormFields.tsx`（复用现有 `DbFormFields` 并改名）；
- `validatePassword` / `validateUsername` 校验规则沿用 `utils/credential`，不在页面内重复实现。

### 3.3 `views/User/Password.tsx`

- 目录改为 PascalCase（`views/User/`）；
- 改密表单与 SM2 加密提交逻辑抽到 `usePassword.ts`；
- 保持「改密成功后强制退出重新登录」的既有行为。

## 4. 保持不变

- **路由 URL**：`#/login`、`#/setup`、`#/captcha`、`#/user/password`、`#/error/safe-entry`、`#/:entry/login` 全部不变；
- 仅修改 `src/router/index.tsx` 中对应 lazy import 路径，路径字符串一律不动；
- 接口层不动：`src/api/auth.ts`、`src/api/setup.ts`；
- 类型层不动：`src/types/auth/**`、`src/types/setup/**`；
- 认证与加密契约（SM2、验证码）一律不变。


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
