# gvt activate — 激活 Git 预提交钩子

在当前项目中激活 `.githooks` 预提交钩子。适用于新设备克隆项目后一键激活钩子拦截，无需手动执行 `git config` 或 `scripts/install-hooks.sh`。

## 用法

```bash
gvt activate                # 激活当前项目的 git 钩子
```

> 无需任何参数，在项目根目录（或任意子目录）执行即可。

## 适用场景

| 场景 | 说明 |
|------|------|
| 新设备克隆 | 在新设备上 `git clone` 了已有 gvt 配置的项目，需要激活钩子拦截 |
| 钩子丢失 | 误删了 `.githooks` 目录或 `git config core.hooksPath` 配置丢失 |
| 重新生成 | 想重新生成 `pre-commit` 钩子脚本（如 gvt 升级后钩子模板更新） |

## 执行内容

此命令会依次完成以下操作：

1. **创建/覆盖 `.githooks/pre-commit`** — 生成调用 `gvt hook -t` 的钩子脚本
2. **创建/覆盖 `scripts/install-hooks.sh`** — 便捷激活脚本（供非 gvt 用户使用）
3. **执行 `git config core.hooksPath .githooks`** — 激活钩子目录
4. **确保 `.gitignore` 包含 `.gvtLog/`** — 避免日志文件误提交

## 与其他命令的关系

| 命令 | 作用 | 是否激活钩子 |
|------|------|-------------|
| `gvt init` | 从模板创建新项目 | ✅ 自动激活 |
| `gvt add` | 注册模块钩子检查 | ✅ 自动激活 |
| `gvt activate` | **仅激活钩子**（不创建模块配置） | ✅ |
| `scripts/install-hooks.sh` | 手动执行脚本激活 | ✅ |

> `gvt activate` 与 `gvt add` 的区别：`gvt add` 会创建模块检查配置（`.gvt/hook/*.toml`）并顺带激活钩子；`gvt activate` 仅负责激活钩子本身，不涉及模块配置。适用于已有配置但钩子未激活的场景（如新设备克隆）。

## 检测逻辑

命令会自动向上查找项目根目录（优先查找 `.gvt/` 目录，回退到 `.git/` 目录）。如果未检测到 `.gvt/hook/` 配置目录，会给出警告提示使用 `gvt add` 注册检查模块。

## 典型工作流

```bash
# 新设备克隆项目后的标准流程
git clone <repo-url>
cd <project>
gvt activate                  # 激活钩子拦截

# 验证钩子已激活
git config core.hooksPath     # 应输出 .githooks
gvt hook ls                   # 查看已注册的检查模块
```

> 激活后，每次 `git commit` 将自动触发 `gvt hook -t` 代码检查。如需跳过检查，使用 `git commit --no-verify`。
