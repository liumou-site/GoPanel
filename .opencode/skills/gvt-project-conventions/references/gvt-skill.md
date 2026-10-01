# gvt skill — AI Skill 文件生成

为已有项目生成/更新 AI 辅助开发所需的 Skill 文件，覆盖项目架构、编码规范、GVT 工具链使用等全部功能场景。

## 用法

```bash
gvt skill                  # 生成（默认覆盖已有文件，默认 auto 检测 IDE）
gvt skill --force          # 强制覆盖已有文件（已默认覆盖，此参数保留向后兼容）
gvt skill --name my-app    # 指定项目名称
gvt skill --user           # 安装到用户级 skill 目录（~/.config/opencode/skills/），全局可用
```

## 参数

| 参数 | 说明 |
|------|------|
| `--force` | 强制覆盖已有 Skill 文件（已默认覆盖，保留向后兼容） |
| `--name` | 指定项目名称（默认从 `go.mod` 或目录名推断） |
| `--user` | 安装到用户级 skill 目录（`~/.config/opencode/skills/`），全局可用 |
| `-i` / `--ide` | 指定 AI 工具（不带点号前缀；可重复）。可选值：`claude`、`codebuddy`、`cursor`、`windsurf`、`trae`、`agents`、`opencode`、`auto`。默认 `auto`：自动检测项目中已有的 IDE 目录并安装；未检测到时提示退出 |

## 生成的文件

```
.opencode/skills/gvt-project-conventions/
├── SKILL.md                    # 主 Skill 定义
└── references/
    ├── conventions.md          # 编码规范参考
    ├── gvt-init.md             # gvt init 命令详解
    ├── gvt-add.md              # gvt add 命令详解
    ├── gvt-hook.md             # gvt hook 命令详解
    ├── gvt-docker.md           # gvt docker 命令详解
    ├── gvt-doc.md              # gvt doc 命令详解
    ├── gvt-skill.md            # gvt skill 命令详解
    ├── gvt-clean.md            # gvt clean 命令详解
    ├── gvt-bump.md             # gvt bump 命令详解
    ├── gvt-release.md          # gvt release 命令详解
    ├── gvt-update.md           # gvt update 命令详解（更新钩子配置）
    ├── gvt-upgrade.md           # gvt upgrade 命令详解（升级 gvt 自身）
    └── gvt-completion.md       # gvt completion 命令详解

.claude/skills/gvt-project-conventions      → 符号链接（兼容 Claude Code）
.agents/skills/gvt-project-conventions      → 符号链接（兼容通用 Agent）
.trae/skills/gvt-project-conventions        → 符号链接（兼容 Trae IDE）
.codebuddy/skills/gvt-project-conventions   → 符号链接（兼容 CodeBuddy）
.windsurf/skills/gvt-project-conventions    → 符号链接（兼容 Windsurf IDE）
.cursor/skills/gvt-project-conventions      → 符号链接（兼容 Cursor IDE）
```

## 兼容的 AI 工具

| 工具 | 路径 | 说明 |
|------|------|------|
| OpenCode | `.opencode/skills/` | 原始文件 |
| Claude Code | `.claude/skills/` | 符号链接 |
| 通用 Agent | `.agents/skills/` | 符号链接 |
| Trae IDE | `.trae/skills/` | 符号链接 |
| CodeBuddy | `.codebuddy/skills/` | 符号链接 |
| Windsurf IDE | `.windsurf/skills/` | 符号链接 |
| Cursor IDE | `.cursor/skills/` | 符号链接 |

> Windows 下符号链接可能需要管理员权限，自动降级为文件复制。

## 使用场景

### 自动检测 IDE（推荐）

```bash
gvt skill                  # 自动检测项目中已有的 IDE 目录并安装
gvt skill -i auto          # 同上，显式指定 auto
```

如果项目中已有 `.claude` 或 `.cursor` 等目录，会自动为这些 IDE 创建符号链接。
若未检测到任何 IDE 目录，会提示 `未检测到 IDE 目录，请使用 -i 指定` 并正常退出。

### 指定 IDE 安装

```bash
gvt skill -i claude -i cursor              # 指定 Claude + Cursor
gvt skill --ide claude --ide agents        # 长格式
```

传入 `auto` 时，其他 `-i` 参数会被忽略并输出警告：

```bash
gvt skill -i auto -i claude
# 警告：检测到 -i auto，将忽略其他 IDE 参数: .claude
```

### 初始化后立即生成

```bash
gvt init my-project
cd my-project
gvt skill --name my-project
```

### 更新已有项目的 Skill

当 GVT 版本升级或项目规范变更时，重新生成：

```bash
gvt skill --force          # 强制覆盖更新
```

### 自定义 Skill 内容

生成的 Skill 文件基于模板，使用 `GoPanel` 占位符。如需自定义：

1. 运行 `gvt skill` 生成初始版本
2. 直接编辑 `.opencode/skills/gvt-project-conventions/SKILL.md`
3. 在 `references/` 目录添加更多参考文档

## 模板变量

| 变量 | 来源 | 示例 |
|------|------|------|
| `GoPanel` | `--name` 参数 / go.mod / 目录名 | `my-project` |
