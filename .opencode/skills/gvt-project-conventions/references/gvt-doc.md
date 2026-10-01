# gvt doc — 生成开发规范文档

从钩子模块配置生成模块自身的开发规范 Markdown 文档（`CONVENTIONS.md`）。模块名通过 `gvt ls` 查看。

## 用法

```bash
gvt doc                              # 重新生成所有已启用模块的规范文档
gvt doc backend                      # 只为后端模块生成
gvt doc portal --out CODING_STANDARDS.md
```

不带参数时，`gvt doc` 为所有已启用的钩子模块重新生成规范文档；指定模块名时只生成该模块的文档。输出文件默认 `CONVENTIONS.md`，始终覆盖写入。

## 参数

| 参数 | 说明 |
|------|------|
| `--out` | 输出文件名（默认 `CONVENTIONS.md`） |

## 自动生成

`gvt add` 注册模块时会自动为**所有已启用模块**生成规范文档，无需手动执行。修改 `.gvt/hook/` 配置后，直接运行 `gvt doc` 手动重新生成所有模块文档。

## 文档结构

生成的文档包含：

1. **基本信息**：模块目录、启用状态、类型、GVT 版本、包管理器、默认构建模式、排除目录、样式目录、规范文档、GOWORK/绑定钩子、内联样式开关
2. **检查项详情**：每个检查项的状态、命令、行数阈值、入口包、排除目录、构建模式、自动修复、编译入口（go_build 多入口）等
3. 尾部说明：指出如何重新生成文档

## 典型场景

```bash
# 修改配置后一次性重新生成所有模块文档
vim .gvt/hook/backend/backend.toml
gvt doc

# 只需更新单个模块
gvt doc backend
```

> 文档始终覆盖写入。使用 `gvt doc` 重新生成所有模块，或指定模块名（来自 `gvt ls`）只更新单个模块。