# GoPanel 管理后台前端规范

> 适用目录：`frontend/management`
> 参考样板：`/home/l/git/cnb/AuthorizationManagement/frontend`
> 本规范是新增页面、改造旧页面的首要依据，与本规范冲突的旧代码应在对应模块重构时修正。

## 1. 技术栈

| 项 | 选型 |
|---|---|
| 语言 | TypeScript（严格模式） |
| 框架 | React 19 + React Router 7（hash 模式） |
| UI | Ant Design 6 + @ant-design/icons |
| 请求 | axios（统一封装于 `src/api/client.ts`） |
| 构建 | Vite 8 |
| 校验 | oxlint + Prettier + `tsc --noEmit` |
| 其他 | dayjs、echarts、zod、xterm（终端）、sm-crypto（国密） |

## 2. 目录结构

```
src/
├── api/            # 接口层：扁平 api/<模块>.ts，只放接口函数
├── components/     # 跨模块公共组件（AppLayout、PageTitle 等）
├── context/        # React Context（Auth、Theme）
├── hooks/          # 跨模块公共 hook 与 use<模块> 业务 hook
├── router/         # 路由表、守卫、菜单
├── styles/         # 全局样式
├── types/          # 类型定义，按模块分子目录
├── utils/          # 纯工具函数
└── views/          # 页面，按「模块」组织
    └── <模块>/
        ├── index.tsx        # 模块页面唯一入口（编排层）
        ├── <模块>Columns.tsx # 表格列定义
        ├── <模块>Toolbar.tsx # 工具栏 / 筛选栏
        ├── <模块>Form.tsx    # 新增/编辑表单（弹窗）
        └── components/       # 仅本模块使用的子组件
```

### 目录与文件命名

- 页面模块目录：**PascalCase**，如 `views/Bastion/`、`views/Customers/`（参考项目一致）。
- 页面入口统一为 `index.tsx`；模块内其他文件使用 PascalCase，文件名带模块前缀：`BastionColumns.tsx`、`BastionToolbar.tsx`。
- hook 文件：`useXxx.ts`；类型 / 工具 / 非组件模块：camelCase。
- 样式文件与模块同目录：`bastion.css`、`terminal.css`。

## 3. 单文件 250 行硬约束

**任何 `.ts` / `.tsx` 源文件不得超过 250 行。**

超限拆分策略（按优先级）：

1. 数据逻辑（请求、列表、分页、增删改状态）抽到 `src/hooks/use<模块>.ts`；
2. JSX 块按职责拆为子组件：列定义 → `<模块>Columns.tsx`，工具栏 → `<模块>Toolbar.tsx`，表单字段 → `<模块>FormFields.tsx`；
3. 常量、映射表（如状态颜色）抽到 `constants.ts`；
4. 弹窗结果区等大块 JSX 抽为同目录独立组件。

`index.tsx` 只保留：状态编排、事件回调串联、子组件组合，不写大段 JSX 与数据处理细节。

行数检查：

```bash
find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'
```

## 4. 页面模块标准分工

以列表型模块为标准（参考 `AuthorizationManagement/.../views/Customers/`）：

| 文件 | 职责 |
|---|---|
| `index.tsx` | 编排：持有弹窗开关等 UI 状态，串联 hook 与回调，组合各子组件 |
| `use<模块>.ts` | 数据逻辑：列表数据、loading、分页、查询、增删改、连通性检测 |
| `<模块>Columns.tsx` | 列定义工厂函数，入参为回调集合，返回 `ColumnsType` |
| `<模块>Toolbar.tsx` | 筛选输入与操作按钮 |
| `<模块>Form.tsx` | 新增/编辑弹窗；`FormInstance` 由 `index.tsx` 创建并传入 |

约定：

- Form 弹窗组件不自行创建 form 实例，由页面通过 props 传入（与参考项目一致），保证页面能 `setFieldsValue` / `validateFields`。
- 列定义用工厂函数（如 `BastionColumns(props)`），不在模块级持有可变状态。

## 5. 类型规范

GoPanel 沿用**嵌套模块目录**（与参考项目的扁平 `_requests.ts` 不同，此为项目既定约定）：

```
types/<模块>/
├── request.ts    # 入参类型
├── response.ts   # 出参 / 实体类型
└── index.ts      # 桶文件，re-export 本模块类型
```

- 新模块在 `src/types/index.ts` 追加 `export * from "./<模块>"`。
- 跨模块共享类型放 `types/common/`。
- 后端统一响应为 `{ code, data, message, request_id? }`，code === 200 时 client 自动解包 `data`；前端类型直接描述**解包后**的数据结构。

## 6. 接口层规范

- 每个模块一个扁平文件：`src/api/<模块>.ts`，禁止再建 `api/<域>/` 嵌套子目录。
- 必须使用 `src/api/client.ts` 导出的 `request`，禁止自行 `axios.create`。
- 接口函数命名：`get<模块>List` / `add<模块>` / `edit<模块>` / `delete<模块>`；URL 以 `/<模块>` 为资源前缀，REST 风格。
- 凭据类字段（密码、私钥）只在请求时上行；实体类型中凭据字段不参与响应。
- 错误文案由后端提供，前端用 `reportError(err, fallback)` 统一处理。

## 7. 样式规范

- 全局样式仅放 `src/styles/`；模块样式与模块同目录，类名加模块前缀（如 `bastion-toolbar`）避免污染。
- 优先使用 antd 组件与 token，不写全局裸标签选择器。

## 8. 验证方式

```bash
npm run typecheck     # tsc --noEmit，必须通过
npm run lint          # oxlint
find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'   # 必须无输出
```

## 9. 开发约束（AI / 协作者共同遵守）

- 不主动创建文档，仅在用户明确要求时创建（本目录文档即按此约定产生）。
- 优先编辑已有文件，不新增非必要文件；文件路径必须基于实际目录，不臆测。
- 重构时保持路由 URL、组件对外行为不变，只调整文件组织与内部结构。
- 不提交代码，除非用户明确要求。
