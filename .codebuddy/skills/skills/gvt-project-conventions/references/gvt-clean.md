# gvt clean — 清理前端依赖

扫描项目中的前端模块，清理 `node_modules` 目录和包管理器缓存。

## 用法

```bash
gvt clean                              # 自动扫描并清理所有前端模块
gvt clean --cache                      # 同时清理包管理器缓存
gvt clean --dry-run                    # 仅预览，不实际删除
gvt clean --dir frontend/portal        # 只清理指定目录
gvt clean --dir portal --dir admin     # 清理多个目录
```

## 参数

| 参数 | 说明 |
|------|------|
| `--cache` | 同时清理包管理器缓存（npm/pnpm/yarn） |
| `--dry-run` | 仅预览要删除的内容，不实际执行 |
| `--dir` | 指定目录（可多次使用） |

## 扫描策略

按优先级依次尝试：

1. **配置优先**：若存在 `.gvt/hook/` 配置，直接读取已注册的模块列表
2. **目录扫描**：扫描项目根目录的直接子目录（depth=1），查找包含 `package.json` 的目录
3. **包管理器检测**：通过 lockfile 识别使用的包管理器：
   - `pnpm-lock.yaml` → pnpm
   - `yarn.lock` → yarn
   - `package-lock.json` → npm

## 清理操作

### node_modules 删除

- **Windows**：使用 `cmd /c rmdir /s /q`（原生 NTFS 批量删除）
- **Linux/macOS**：使用 `os.RemoveAll`

### 缓存清理

使用各包管理器的官方命令：

```bash
npm cache clean --force       # npm
pnpm store prune              # pnpm
yarn cache clean              # yarn
```

## 典型场景

```bash
# 清理所有前端模块的 node_modules
gvt clean

# 同时清理缓存（释放更多磁盘空间）
gvt clean --cache

# 先预览再决定
gvt clean --dry-run

# 只清理特定模块
gvt clean --dir frontend/portal --dir frontend/admin
```
