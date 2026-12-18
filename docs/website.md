# 官网与文档站（site）

官网落地页与面向使用者的文档统一在仓库根 `site/`，由 React 19 + Vite 8 构建成单页静态站：

```
site/
├── index.html              # 入口 HTML（SEO / OG / 首屏主题脚本）
├── edgeone.json            # EdgeOne Pages 构建与缓存配置
├── edge-functions/
│   └── api/release.js      # 边缘函数：GET /api/release，读取 CNB 最新 Release
├── scripts/
│   └── snapshot-release.mjs  # 构建期快照：prebuild 生成 public/api/release.json
├── docs/                   # 文档正文（Markdown 源文件）
│   ├── index.md            # 文档首页
│   ├── guide/              # 功能说明
│   ├── deploy/             # 安装与部署
│   ├── reference/          # CLI / 配置 / 环境变量 / API / 技术栈 / 商店规范
│   ├── developer.md        # 开发指引（精简版）
│   ├── contributing.md     # 参与贡献
│   └── changelog.md        # 更新日志（近期摘要）
├── src/
│   ├── App.tsx             # 落地页与文档视图按 hash 路由切换
│   ├── components/DocsPage.tsx  # 文档导航与正文渲染
│   ├── data/docs.ts        # 文档目录与分组（新增文档要登记到这里）
│   ├── data/               # 站点数据：链接、模块、能力、部署、FAQ、演示数据
│   ├── utils/markdown.ts   # 轻量 Markdown 渲染（无运行时依赖）
│   └── styles/docs.css     # 文档视图样式
└── public/                 # favicon、logo、robots.txt、og.png 等静态资源
```

图标与配色不在这里维护：仓库根的 `brand/` 是唯一来源，改完跑 `python3 brand/export.py`
重新导出位图。详见 [brand/README.md](../brand/README.md)。

## 本地开发

```bash
cd site
pnpm install
pnpm run dev        # 本地预览（http://localhost:4173）
pnpm run build      # 类型检查 + 构建到 dist/
pnpm run preview    # 预览构建产物
```

文档首页：`http://localhost:4173/#/docs/index`。`pnpm run build` 先跑 `prebuild`
生成 `public/api/release.json`；CNB 不可达时只告警、不阻断构建。

## 文档写作约定

- **单一来源**：安装步骤只在 `site/docs/deploy/` 下维护一次；主 README 的「安装与部署」一节只做跳转
- **新增页面**：在 `site/docs/` 对应目录新建 `.md`，并到 `site/src/data/docs.ts` 的 `DOC_GROUPS` 登记标题和分组
- **链接**：正文里的站内 Markdown 链接用绝对路径（如 `/deploy/quickstart`、`/reference/cli`），
  渲染时自动改写成 `#/docs/...`；深目录里不要用相对路径
- **准确性优先**：命令行参数 / 环境变量 / 接口以代码为准
  （参数定义与帮助文本在仓库根 `cli_flags.go` / `main.go`；环境变量接线在 `internal/config/`），
  不要照抄旧文档

## 发布

`master` push 且命中 `site/**`、`.cnb/site.yml` 或 `.cnb.yml` 时，`.cnb/site.yml`
用 `node:22-alpine` 执行 `corepack pnpm install --frozen-lockfile && corepack pnpm run build`，
再由 `tencentcom/deploy-eopages` 把 `site/dist` 上传到 EdgeOne Pages 项目 `gopanel`。
Token 从 `liumou178/secrets` 的 `envs.yml` 注入 `EDGEONE_PAGES_API_TOKEN`，仓库不存明文。

边缘函数 `site/edge-functions/api/release.js` 与静态产物分开部署；未部署函数时前端自动
回退到构建期快照 `dist/api/release.json`。文档使用 hash 路由，静态托管无需服务端 rewrite。

## 与仓库内文档的关系

| 文档 | 定位 |
|------|------|
| `site/docs/` | **面向使用者**的官网文档（本文件描述的对象） |
| `docs/` | 面向开发者的内部文档（开发指引、商店规范、专题记录） |
| `README.md` | 仓库门面：概览 + 跳转，细节交给官网 |
