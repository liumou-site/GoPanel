# 官网与文档站（VitePress）

面向使用者的文档（指南 / 安装部署 / 参考手册）全部收敛到官网，源码就在本仓库：

```
frontend/vitepress/
├── .vitepress/config.mts   站点配置（导航、侧边栏、搜索、编辑链接）
├── index.md                首页（home 布局：hero + 特性网格）
├── guide/                  功能说明（19 篇）
├── deploy/                 安装与部署（独立成册，11 篇）
├── reference/              参考手册（CLI / 环境变量 / 配置 / API / 技术栈 / 商店规范）
├── developer.md            开发指引（精简版）
├── contributing.md         参与贡献
├── changelog.md            更新日志（近期摘要）
└── public/                 站点资源
    ├── logo.png            hero 与主题 logo（512×512，由 brand/ 导出）
    └── logo.svg            favicon（矢量，随 brand/ 图标源同步）
```

图标与配色不在这里维护：仓库根的 `brand/` 是唯一来源，改完跑 `python3 brand/export.py`
重新导出位图。详见 [brand/README.md](../brand/README.md)。

## 本地开发

```bash
cd frontend/vitepress
pnpm install
pnpm run dev        # 本地预览（默认 5173）
pnpm run build      # 产出 .vitepress/dist
pnpm run preview    # 预览构建产物
```

> `node_modules/`、`.vitepress/dist/`、`.vitepress/cache/` 均由
> `frontend/vitepress/.gitignore` 忽略，不要提交。

## 文档写作约定

- **单一来源**：安装步骤只在 `deploy/` 下维护一次；主 README 的「安装与部署」一节只做跳转
- **新增页面**：在对应目录新建 `.md`，并到 `.vitepress/config.mts` 的 `sidebar` 里登记
  （侧边栏按 `/guide/`、`/deploy/`、`/reference/` 三个前缀分块）
- **链接**：站内用绝对路径（如 `/deploy/docker`），避免相对路径在深目录下失效
- **准确性优先**：命令行参数 / 环境变量 / 接口以代码为准
  （参数定义与自动生成的帮助文本在仓库根 `main.go` / `cli_flags.go` 与
  `cmd/statistics/main.go`；环境变量接线在 `internal/config/env.go`），不要照抄旧文档

## 发布（流水线已移除，2026-11-10）

原先 `master` push 会触发 `.cnb/dev.yml` 的 `website` 并行流水线
（改动判据 → VitePress 构建 → 上传腾讯云 EdgeOne Pages，ISSUE #196 的
「站点产物指纹」逻辑见 Git 历史）。按「流水线移除官网部署任务」的要求，
整条官网线已删除：

- 删除 `.cnb/dev.yml` 的 `website` job；
- 删除 `.cnb/dev-produce.yml` 的 `.paths-website`、
  `.site-changed-cnb`、`.site-build-cnb`、`.site-deploy-cnb` 片段；
- 删除 `.cnb/checks.yml` 的 `.check-site-changed-cnb` 自检与
  `.cnb/release.yml` 里的对应 stage；
- 删除 `scripts/cnb/site-changed.sh`、`site-build.sh`、`site-deploy.sh`、
  `check-site-changed.sh`；
- `scripts/cnb/check-dev-multistage.sh` 改为反向红线：`website` 流水线
  不得被悄悄加回来。

站点源码与文档写作流程不受影响，官网此后由人工 / 其他渠道发布：

```bash
cd frontend/vitepress
pnpm install
pnpm run build      # 产出 .vitepress/dist，交给任意静态托管即可
```

> VitePress 文档站仍按上述方式人工发布；新的官网落地页位于仓库根 `site/`
> （React 19 + Vite 单页），已由 `.cnb/site.yml` 在 `master` push 且命中
> `site/**` 时自动构建并发布到 EdgeOne Pages 项目 `gopanel`（独立流水线，
> 凭据为 `liumou178/secrets` 中的 `EDGEONE_PAGES_API_TOKEN`）。


## 与仓库内文档的关系

| 文档 | 定位 |
|------|------|
| `frontend/vitepress/` | **面向使用者**的官网与文档站（本文件描述的对象） |
| `docs/` | 面向开发者的内部文档（开发指引、商店规范、专题记录） |
| `README.md` | 仓库门面：概览 + 跳转，细节交给官网 |
