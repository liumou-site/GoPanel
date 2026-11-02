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
  （`internal/app/usage.go`、`internal/config/env.go`），不要照抄旧文档

## 构建与部署（CNB 流水线）

`master` push 会触发 `.cnb/dev.yml` 的 `website` 并行流水线，共三步：

| 阶段 | 脚本 | 说明 |
|------|------|------|
| 改动判据 | `scripts/cnb/site-changed.sh` | 站点产物会不会变？不变就到此为止 |
| 构建 | `scripts/cnb/site-build.sh` | 构建 VitePress 站点 |
| 部署 | `scripts/cnb/site-deploy.sh` | 上传到腾讯云 EdgeOne Pages 项目 `gopanel-website` |

### 只有官网真的有改动才部署（ISSUE #196）

改 README 一个错字、补一条 CHANGELOG、换个 `brand/*.svg` 但没重新导出——
这些改动**不会让站点变**，以前却各会白跑一次构建 + 一次 EdgeOne 部署
（额度按账号算，很贵）。现在多了一道判据：

- **比指纹，不比文件名**：站点构建真正会读的每个文件
  （`frontend/vitepress/` 下源码 + 被页面/配置引用的 `public/` 资源 + 仓库根 `logo.png`）
  各取 SHA-256，汇成一个「站点产物指纹」；
- **和上次部署的那份比**：基准来自 Git 历史里最近一次部署留下的
  `site-fingerprint: <sha256>` 标记（在 commit message 里，随仓库走、
  可 `git log --grep site-fingerprint` 审计，不依赖缓存）；
- **结论**：指纹没变就不构建、不部署，日志里直接写出原因与两个指纹；
  指纹变了才构建部署，**部署成功后**才把本次指纹写回 commit message
  （`[skip ci]`，只改 message、不产生新 commit）作为下次的基准。
  部署失败则不写回——站点还是旧的那份，基准也得留在旧的那份。

强制补一次部署（排障 / 手工触发）：给 `website` 流水线设 `SITE_FORCE_DEPLOY=1`。

判据本身有门禁盯着（`scripts/cnb/check-site-changed.sh`，在 PR 与发布流水线里跑）：
它用真实文件操作 + 真实 git 历史验证「站内内容改动必判有改动；
README / CHANGELOG / LICENSE / 未引用资源 / 构建脚本的改动必判无改动」。

要点：

- 跑**根组织 ARM64 自托管构建机**（与二进制线同一落点）
- job 声明 `docker: {image: docker.cnb.cool/liumou_site/docker/node:latest}` 作为**模式自适应开关**：
  宿主机直跑节点上被平台忽略（脚本改走 `docker run <同一镜像>`），
  容器模式节点上生效（脚本就地执行）
- 凭据 `EDGEONE_API_TOKEN` 由 job 的 `imports` 提供
  （`https://cnb.cool/liumou178/secrets/-/blob/main/envs.yml`，ISSUE #178 起随仓库迁到个人命名空间），
  缺失时**明确失败**
- 部署命令为 `npx -y edgeone@latest makers deploy <dist> -n <项目名> -t <token>`
  （子命令是 `makers`，`pages` 只是已废弃别名）
- 需要新增/修改部署目标时改 `scripts/cnb/site-deploy.sh` 的默认值
  （`EDGEONE_PROJECT_NAME` 等，均可用环境变量覆盖）

排障（本地只校验不部署）：

```bash
EDGEONE_API_TOKEN=x SITE_DEPLOY_DRY_RUN=1 bash scripts/cnb/site-deploy.sh
```

排障（部署判红怎么看）：

| 日志特征 | 根因 | 处理 |
|----------|------|------|
| `Build count exceeds monthly limit` | EdgeOne 账号的每月构建/部署次数用尽（按账号算，不按项目），与代码无关 | 控制台看用量、等下个计费周期或升套餐；临时可给 website 流水线设 `SITE_DEPLOY_ALLOW_QUOTA_FAIL=1` 让它只告警 |
| `❌ 未找到官网产物目录` | 构建 stage 被 skip（ifModify 与部署不同源）、产物没生成 | 检查 `.paths-website` 是否覆盖本次改动 |
| `>>> 官网改动判据：站点产物未变 … 跳过构建` | 正常行为：本次改动没进站点（ISSUE #196） | 若确认站点该变，看日志里两个指纹，用 `SITE_FORCE_DEPLOY=1` 强制补一次 |
| `❌ 工具链镜像不可用` | 拉官网 node 镜像失败（registry 波动） | 用 `CNB_IMAGE_PULL_RETRY` 放大重试次数后重跑 |

> `SITE_DEPLOY_ALLOW_QUOTA_FAIL=1` 只是临时放行：开久了官网会静默停更，额度恢复后要记得撤掉。

## 与仓库内文档的关系

| 文档 | 定位 |
|------|------|
| `frontend/vitepress/` | **面向使用者**的官网与文档站（本文件描述的对象） |
| `docs/` | 面向开发者的内部文档（开发指引、商店规范、专题记录） |
| `README.md` | 仓库门面：概览 + 跳转，细节交给官网 |
