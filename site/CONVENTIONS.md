# site 开发规范

> 本文档由 `gvt doc` 从 `.gvt/hook/` 配置文件自动生成，请勿手动编辑。
> This document is auto-generated from `.gvt/hook/` config. Do not edit manually.

## 基本信息

- **目录**：`site`
- **状态**：启用 (Enabled)
- **模块类型**：frontend
- **前端框架**：react
- **GVT 版本**：v1.11.0
- **包管理器**：pnpm
- **默认构建模式**：dev

## 检查项

### 单文件行数检查 / Line count check

- **状态**：启用 (Enabled)
- **行数限制**：
  - 警告阈值：250 行
  - 最大上限：300 行
  - 测试文件：
    - 警告阈值：300 行
    - 最大上限：500 行

### 格式化检查 / Format check

- **状态**：未启用 (Disabled)

### 代码规范检查 / Lint check

- **状态**：未启用 (Disabled)

### Vue 类型检查 / Vue type check (vue-tsc)

- **状态**：未启用 (Disabled)

### TS 类型检查 / TS type check (tsc)

- **状态**：启用 (Enabled)
- **命令**：`npx --no-install tsc --noEmit`

### 模板内联样式检查 / Inline style template check

- **状态**：未启用 (Disabled)

### <style> 块内联样式检查 / Inline style block check

- **状态**：未启用 (Disabled)

### 相对导入检查 / Relative imports check

- **状态**：未启用 (Disabled)

### 错误处理检查 / Error handling check

- **状态**：启用 (Enabled)

### 构建检查 / Build check

- **状态**：启用 (Enabled)
- **命令**：`npx vite build`
- **构建模式**：
  - `dev`：`npx vite build --mode development`  (env: NODE_ENV=development)
  - `test`：`npx vite build --mode testing`  (env: NODE_ENV=testing)
  - `prod`：`npx vite build --mode production`  (env: NODE_ENV=production)

---

> 修改此文档对应的配置后，运行 `gvt doc site` 重新生成；运行 `gvt doc` 重新生成所有模块文档。
