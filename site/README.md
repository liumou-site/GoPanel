# GoPanel 官网（site）

GoPanel 官方落地页：沿用 share-go 官网的深色液态玻璃单页结构，按 GoPanel 品牌配色（`brand/README.md`）与产品能力重做。纯静态单页 + 一个 EdgeOne 边缘函数（`/api/release` 实时读取 CNB 最新 Release）；面向使用者的完整文档仍在 `frontend/vitepress/`（docs.gopanel.liumou.site）。

## 技术栈

- React 19 + TypeScript 7 + Vite 8，零运行时依赖、无外部字体 / CDN 请求
- 样式按区块拆分在 `src/styles/`，设计令牌集中在 `tokens.css`
- 文案与数据集中在 `src/data/`，改内容不用动组件
- 公共资源：`public/logo.svg`、`favicon.svg` 来自 `brand/`，favicon 位图来自管理台 public

## 目录结构

```
site/
├── edgeone.json            # EdgeOne Pages 配置（构建命令、输出目录、响应头）
├── edge-functions/
│   └── api/release.js      # EdgeOne 边缘函数：GET /api/release，实时读取 CNB 最新 Release
├── scripts/
│   └── snapshot-release.mjs  # 构建期快照：prebuild 生成 public/api/release.json
├── index.html              # 入口 HTML（SEO / OG / 首屏主题脚本）
├── public/                 # 静态资源：favicon、logo、robots.txt、site.webmanifest、og.png
├── src/
│   ├── main.tsx / App.tsx  # 入口与页面组装
│   ├── components/         # 区块组件（Nav / Hero / ConsoleDemo / Features / Modules / Deploy / ...）
│   │   └── demo/           # 管理台交互演示台的各个视图
│   ├── data/               # 站点数据：链接、模块、能力、部署、FAQ、演示数据
│   ├── hooks/              # useTheme / useReveal / useLatestRelease
│   ├── styles/             # 设计令牌与各区块样式
│   └── utils/              # copyText、release（最新版本请求与格式化）
└── dist/                   # 构建产物（不提交）
```

## 本地开发

```bash
cd site
npm install
npm run dev        # http://localhost:4173
npm run build      # 类型检查 + 构建到 dist/
npm run preview    # 预览构建产物
```

`npm run build` 会先执行 `prebuild`（`scripts/snapshot-release.mjs`）：调用同一个边缘函数逻辑读取 CNB 最新 Release，写入 `public/api/release.json`；取不到时只告警、不阻断构建。

## 最新版与下载链接

- `edge-functions/api/release.js` 请求 CNB 公开的 `https://cnb.cool/liumou178/GoPanel/-/releases/latest`，提取 `tag`、`publishedAt` 与全部资产的名称 / 大小 / SHA256 / 下载直链。
- 前端始终先请求 `/api/release`，失败退回同源静态快照 `/api/release.json`，仍失败才隐藏版本徽标并降级为 Releases 链接。
- 部署区展示 Linux 二进制（`GoPanel-linux-amd64/arm64.tar.gz`、统计端二进制）与 `SHA256SUMS`；发新版无需改官网代码，带边缘函数时实时生效。

## 部署到腾讯云 EdgeOne Pages

`edgeone.json` 已声明构建与缓存配置：安装 `npm ci`、构建 `npm run build`、输出目录 `./dist`、Node `22.11.0`。

### 方式一：CNB 流水线自动发布（推荐）

仓库已配置 `.cnb/site.yml`：`master` push 且改动命中 `site/**`（或 `.cnb/site.yml`、`.cnb.yml`）时，用 `node:22-alpine` 执行 `npm ci && npm run build`，再由 `tencentcom/deploy-eopages` 插件上传到 EdgeOne Pages 项目 `gopanel`。Token 从 `liumou178/secrets` 的 `envs.yml` 注入 `EDGEONE_PAGES_API_TOKEN`，不在仓库存明文。

### 方式二：本地 EdgeOne CLI 部署（手动）

```bash
npm install -g edgeone
edgeone login
cd site
npm run build
edgeone pages deploy ./dist -n gopanel
```

需要把 `edge-functions/` 一并发布时，先用 `edgeone makers deploy -n gopanel`，或按 EdgeOne CLI 文档将 `edge-functions/` 与 `package.json` 放入 `dist/`。

### 方式三：控制台直接上传（应急）

EdgeOne Pages 控制台 → 创建项目 → 直接上传，把 `site/dist` 拖进去或上传 zip（只含静态产物，读取 `dist/api/release.json` 快照）。

## 维护指引

- 改链接（仓库、文档、Release 等）：`src/data/site.ts`
- 改模块卡片 / 能力点：`src/data/modules.ts`
- 改能力卡片：`src/data/features.ts`
- 改部署命令：`src/data/deploy.ts`
- 改在线演示数据：`src/data/demo.ts`
- 改最新版 / 下载解析：`edge-functions/api/release.js`（前端在 `src/utils/release.ts` 与 `src/components/ReleaseDownloads.tsx`）
- 改 FAQ：`src/data/faq.ts`
- 改配色 / 主题：`src/styles/tokens.css`（品牌色唯一来源是 `brand/README.md`，图标从 `brand/` 导出）
- 单文件行数遵守 gvt 门禁：超过 250 行警告、超过 300 行阻断

## 交互说明

- 主题切换：默认跟随系统，手动切换后写入 `localStorage`（`gopanel-site-theme`），首屏脚本提前应用避免闪烁
- 在线演示台：可切换概览 / 容器与服务 / 应用商店 / 网关站点 / 宿主机终端，服务可启停
- 最新版与下载：部署区异步请求 `/api/release`（失败退回 `/api/release.json`），显示最新版本徽标与安装包直链
- 滚动渐显与动画在 `prefers-reduced-motion: reduce` 下自动关闭
- 复制按钮使用 `navigator.clipboard`，非 HTTPS 环境自动降级为 `execCommand`
