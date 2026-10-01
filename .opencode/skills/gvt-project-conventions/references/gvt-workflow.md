# gvt 发版流程 — 从代码变更到发布上线

本文档完整介绍如何使用 gvt 工具链完成从代码变更到版本发布的全流程。适用于所有使用 gvt 管理的项目。

## 流程总览

```
激活钩子 → 编写代码 → 钩子检查 → 提升版本 → 提交推送 → 打标签发布
  gvt activate    gvt hook -t    gvt bump     git commit    gvt release
```

如需构建 Docker 黓像，在打标签后执行：

```
打标签发布 → Docker 镜像构建 → 推送镜像 → 部署
gvt release   gvt docker        (自动)      docker-compose
```

## 阶段一：环境准备（新设备首次）

在新设备克隆项目后，需要先激活 Git 钩子拦截：

```bash
git clone <repo-url>
cd <project>
gvt activate                  # 一键激活 .githooks/pre-commit
```

验证激活状态：

```bash
git config core.hooksPath     # 应输出 .githooks
gvt hook ls                   # 查看已注册的检查模块
```

> 已激活过的设备跳过此步骤。详见 `gvt-activate.md`。

## 阶段二：编写代码

正常编写代码，遵循项目编码规范（详见 `conventions.md`）。

## 阶段三：提交前检查

提交代码时，pre-commit 钩子会自动触发 `gvt hook -t` 检查暂存区文件。

手动检查方式：

```bash
gvt hook -t                   # 仅检查暂存区（等同 pre-commit 行为）
gvt hook                      # 检查所有变更文件（暂存区 + 工作区 + 未跟踪）
gvt hook -a                   # 全项目扫描
gvt hook -m <模块名>           # 仅对指定模块全量检查
gvt hook -q                   # 安静模式（仅写日志，降低上下文成本）
```

检查项因模块类型而异：

| 模块类型 | 检查项 |
|---------|--------|
| 后端 (Go) | format → line_count → param_count（超参时封装为 `XxxParams` 放入 `model/<领域>/params.go`）→ struct_alias → go_vet → go_build → staticcheck → go_test |
| 前端 (Vue) | format → vue-types/ts-types → lint → inline_styles_* → relative_imports → error_handling → line_count → build |
| 前端 (React) | format → ts-types → lint → error_handling → line_count → build |

> 任一检查项失败都会阻止提交。修复后重新 `git add` 即可。详见 `gvt-hook.md`。

## 阶段四：提升版本号

代码变更通过检查后，提升版本号：

```bash
# 预览版本变更（不写入文件）
gvt bump --set <集合名> --patch --dry-run

# 实际提升版本号
gvt bump --set <集合名> --patch    # patch +1（如 0.24.0 → 0.24.1）
gvt bump --set <集合名> --minor    # minor +1（如 0.24.0 → 0.25.0）
gvt bump --set <集合名> --major    # major +1（如 0.24.0 → 1.0.0）
gvt bump --set <集合名> --target 1.2.3  # 直接指定版本号
```

### 版本类型选择

| 变更类型 | 版本级别 | 示例 |
|---------|---------|------|
| Bug 修复、小改动 | patch | `0.24.0 → 0.24.1` |
| 新功能、向后兼容 | minor | `0.24.0 → 0.25.0` |
| 重大变更、不兼容 | major | `0.24.0 → 1.0.0` |

### 代码变更检查

若版本集合配置了 `paths` 字段，`gvt bump` 会自动检查对应路径下是否有未提交的代码变更。无变更时拒绝提升版本，防止误操作。

若配置了 `suffixes`（如 `["go"]`），仅统计匹配后缀的文件变更。

### 多集合版本

项目可维护多套独立版本号：

```bash
gvt bump --set cli --set web --minor    # 同时提升多个集合
gvt bump --set all --patch              # 提升全部集合
gvt bump ls                             # 查看所有集合及当前版本
```

> 详见 `gvt-bump.md`。

## 阶段五：提交并推送

版本号提升后，将代码变更和版本文件一起提交：

```bash
git add .
git commit -m "feat: add new feature"    # 触发 pre-commit 钩子检查
git push origin <branch>
```

> 版本文件必须与代码变更在同一提交中。`gvt release` 会校验最近提交包含版本文件改动。

## 阶段六：打标签发布

确认代码已推送后，执行发布：

```bash
# 预览发布计划（执行全部验证，不实际操作）
gvt release --dry-run

# 正式发布
gvt release
```

### 前置条件

`gvt release` 会依次校验以下条件，任一不满足都会阻止发布：

| 检查项 | 说明 | 不满足时的提示 |
|--------|------|---------------|
| origin 远程 | 必须配置 origin 远程仓库 | 配置 git remote |
| 工作区干净 | 无未提交的已跟踪文件改动 | 先 git add & git commit |
| 提交已推送 | 本地提交已全部推送到 origin | 先 git push origin \<branch\> |
| 版本文件已改 | 最近一次提交包含版本文件改动 | 先 gvt bump 并提交 |

### 发布操作

验证通过后，`gvt release` 自动执行：

1. `git tag vX.Y.Z` — 打标签
2. `git push origin <branch>` — 推送分支
3. `git push origin vX.Y.Z` — 推送标签

> 详见 `gvt-release.md`。

## 阶段七（可选）：Docker 镜像构建

发版后如需构建 Docker 镜像并推送，执行：

```bash
# gvt docker 一键完成：绑定钩子检查 → 交叉编译 → 多架构构建 → 推送
# 无需手动先跑 gvt hook，镜像配置中 hook 字段绑定的钩子会自动执行
gvt docker --tag v<版本号>    # 使用刚发布的版本号作为标签
```

### Docker 构建调试流程

如果 `gvt docker` 构建失败，按以下步骤逐级排查：

```bash
# 步骤 1：仅交叉编译（不构建镜像，不跑钩子）
gvt docker cross -i <镜像名> --no-hook

# 步骤 2：跳过钩子，单镜像本地构建（不推送）
gvt docker -i <镜像名> --local --no-hook

# 步骤 3：含钩子检查的单镜像本地构建
gvt docker -i <镜像名> --local

# 步骤 4：单镜像构建 + 推送
gvt docker -i <镜像名>

# 步骤 5：全部镜像构建 + 推送
gvt docker --tag v<版本号>
```

> Docker 配置和用法详见 `references/gvt-docker.md`。

## 完整示例

以修复一个 Bug 并发布 patch 版本为例：

```bash
# 1. 激活钩子（新设备首次）
gvt activate

# 2. 编写代码（修复 Bug）
# ... 编辑文件 ...

# 3. 提交前检查
gvt hook -t                   # 检查暂存区文件

# 4. 提升版本号
gvt bump --set cli --patch    # 0.24.0 → 0.24.1

# 5. 提交并推送
git add .
git commit -m "fix: resolve issue #123"
git push origin master

# 6. 打标签发布
gvt release

# 7. （可选）构建 Docker 镜像（自动含钩子检查 + 交叉编译 + 多架构构建 + 推送）
gvt docker --tag v0.24.1
```

## 常见问题

### gvt bump 提示"无代码变更"

- 确认代码变更已保存但**尚未提交**（`gvt bump` 检查的是未提交的变更）
- 检查版本集合的 `paths` 配置是否覆盖了实际改动的文件路径
- 若使用了 `suffixes` 过滤，确认改动文件的后缀匹配

### gvt release 提示"版本文件未在最近提交中更改"

- 版本文件需要与代码变更在同一提交中
- 执行 `gvt bump` 后，确保 `git add .` 包含了版本文件

### pre-commit 钩子未触发

- 检查 `git config core.hooksPath` 是否为 `.githooks`
- 运行 `gvt activate` 重新激活
- 临时跳过检查：`git commit --no-verify`（不推荐）

### 新设备克隆后钩子不生效

- 执行 `gvt activate` 一键激活
- 确保 gvt 已安装到 PATH（`gvt --version`）

### Docker 多架构构建失败（arm/v7 等）

- 先用 `gvt docker cross` 验证交叉编译是否通过
- 检查 `.gvt/docker/config.toml` 的 `platforms` 配置
- prebuilt 模式下，确认 Dockerfile 使用了 `${TARGETARCH}${TARGETVARIANT:+-}${TARGETVARIANT}` 匹配文件名
- 详见 `references/gvt-docker.md` 的「多架构构建详解」章节
