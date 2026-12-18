# GoPanel 官网（site）

GoPanel 官方站点：落地页与面向使用者的文档同站交付。沿用 share-go 官网的深色液态玻璃单页结构，按 GoPanel 品牌配色（`brand/README.md`）与产品能力重做；纯静态单页 + 一个 EdgeOne 边缘函数（`/api/release` 读取 CNB 最新 Release）。文档正文在 `docs/`，与落地页共用 hash 路由 `#/docs/...`。

## 技术栈

- React 19 + TypeScript 7 + Vite 8；运行时仅 `react` / `react-dom`，无外部字体 / CDN 请求
- 文档正文为仓库内 Markdown（`docs/**/*.md`），构建时由 Vite 内联；渲染器在 `src/utils/markdown.ts`，不引入运行时依赖
- 样式按区块拆分在 `src/styles/`，设计令牌集中在 `tokens.css`
- 文案与数据集中在 `src/data/`，改内容不用动组件
- 依赖统一用 pnpm，锁文件为 `pnpm-lock.yaml`；CI / EdgeOne 构建走 `corepack pnpm`
- 公共资源：`public/logo.svg`、`favicon.svg` 来自 `brand/`，favicon 位图来自管理台 public

## 目录结构

```
site/
├── edgeone.json            # EdgeOne Pages 配置（构建命令、输出目录、响应头）
├── edge-functions/
│   └── api/release.js      # EdgeOne 边缘函数：GET /api/release，读取 CNB 最新 Release
├── scripts/
│   └── snapshot-release.mjs  # 构建期快照：prebuild 生成 public/api/release.json
├── index.html              # 入口 HTML（SEO / OG / 首屏主题脚本）
├── docs/                   # 文档正文：index / guide / deploy / reference / 开发者文档
├── public/                 # favicon、logo、robots.txt、site.webmanifest、og.png
├── src/
│   ├── main.tsx / App.tsx  # 入口与页面组装（落地页 / 文档视图按 hash 路由切换）
│   ├── components/         # 区块组件（Nav / Hero / ConsoleDemo / Features / Modules / Deploy / ...）
│   │   ├── DocsPage.tsx    # 文档导航、搜索、正文与上/下篇
│   │   └── demo/           # 管理台交互演示台的各个视图
│   ├── data/               # 站点数据 + docs.ts（文档目录分组）
│   ├── hooks/              # useTheme / useReveal / useLatestRelease
│   ├── styles/             # 设计令牌与各区块样式（含 docs.css）
│   └── utils/              # copyText、release、markdown 渲染
└── dist/                   # 构建产物（不提交）
```

## 本地开发

```bash
cd site
pnpm install
pnpm run dev        # http://localhost:4173
pnpm run build      # 类型检查 + 构建到 dist/
pnpm run preview    # 预览构建产物
```

文档入口：`http://localhost:4173/#/docs/index`。`pnpm run build` 会先执行 `prebuild`
（`scripts/snapshot-release.mjs`）：调用同一个边缘函数逻辑读取 CNB 最新 Release，写入
`public/api/release.json`；取不到时只告警、不阻断构建。

## 最新版与下载链接

- `edge-functions/api/release.js` 请求 CNB 公开的 `https://cnb.cool/liumou178/GoPanel/-/releases/latest`，提取 `tag`、`publishedAt` 与全部资产的名称 / 大小 / SHA256 / 下载直链。
- 前端先请求 `/api/release`，失败退回同源静态快照 `/api/release.json`，仍失败才隐藏版本徽标并降级为 Releases 链接。
- 部署区展示 Linux 二进制（`GoPanel-linux-amd64/arm64.tar.gz`）与校验文件；统计端只发 Docker 镜像，不在 Release 中提供二进制。发新版无需改官网代码。

## 部署到腾讯云 EdgeOne Pages

`edgeone.json` 已声明构建与缓存配置：`corepack pnpm install --frozen-lockfile`、
`corepack pnpm run build`、输出目录 `./dist`、Node `22.11.0`。

### 方式一：CNB 流水线自动发布（推荐）

仓库已配置 `.cnb/site.yml`：`master` push 且改动命中 `site/**`、`edgeone.json`
所在目录或流水线配置时，用 `node:22-alpine` 构建，再由 `tencentcom/deploy-eopages`
插件上传到 EdgeOne Pages 项目 `gopanel`。Token 从 `liumou178/secrets` 的 `envs.yml`
注入 `EDGEONE_PAGES_API_TOKEN`，不在仓库存明文。

### 方式二：本地 EdgeOne CLI 部署（手动）

```bash
pnpm add -g edgeone
edgeone login
cd site
pnpm run build
edgeone pages deploy ./dist -n gopanel
```

需要把 `edge-functions/` 一并发布时，先用 `edgeone makers deploy -n gopanel`，或按 EdgeOne CLI 文档将 `edge-functions/` 与 `package.json` 放入 `dist/`。

### 方式三：控制台直接上传（应急）

EdgeOne Pages 控制台 → 创建项目 → 直接上传，把 `site/dist` 拖进去或上传 zip（只含静态产物与文档，读取 `dist/api/release.json` 快照）。

## 维护指引

- 改链接（仓库、文档、Release 等）：`src/data/site.ts`
- 改文档正文：`docs/`；新增/改名后同步 `src/data/docs.ts` 的 `DOC_GROUPS`
- 改文档渲染：`src/utils/markdown.ts`、`src/styles/docs.css`
- 改模块卡片 / 能力点：`src/data/modules.ts`、`src/data/features.ts`
- 改选型对比（与 1Panel / 宝塔面板）：`src/data/comparison.ts`、`src/components/Comparison.tsx`、`src/styles/comparison.css`；完整说明在 `docs/guide/comparison.md`
- 改部署命令：`src/data/deploy.ts`；改 FAQ：`src/data/faq.ts`
- 改最新版 / 下载解析：`edge-functions/api/release.js`（前端在 `src/utils/release.ts` 与 `src/components/ReleaseDownloads.tsx`）
- 改配色 / 主题：`src/styles/tokens.css`（品牌色唯一来源是 `brand/README.md`，图标从 `brand/` 导出）
- 单文件行数遵守 gvt 门禁：超过 250 行警告、超过 300 行阻断（官网不纳入 gvt 模块检查，但保持一致）

## 交互说明

- 文档：点击导航「文档」进入 `#/docs/index`，左侧分组可搜索，正文链接站内跳转，底部有上/下篇
- 主题切换：默认跟随系统，手动切换后写入 `localStorage`（`gopanel-site-theme`），首屏脚本提前应用避免闪烁
- 在线演示台：可切换概览 / 容器与服务 / 应用商店 / 网关站点 / 宿主机终端，服务可启停
- 最新版与下载：部署区异步请求 `/api/release`（失败退回 `/api/release.json`），显示最新版本徽标与安装包直链
- 滚动渐显与动画在 `prefers-reduced-motion: reduce` 下自动关闭
- 复制按钮使用 `navigator.clipboard`，非 HTTPS 环境自动降级为 `execCommand`
