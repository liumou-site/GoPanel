# 参与贡献

欢迎提交 Issue 与 Pull Request。

- 问题反馈：<https://cnb.cool/liumou_site/Panel/GoPanel/-/issues>
- 合并请求：<https://cnb.cool/liumou_site/Panel/GoPanel/-/pulls>

## 提交前

1. 确认能编译：`go build -o GoPanel .`
2. 通过代码质量检查：`gvt hook -t`（暂存文件）或 `gvt hook -a`（全量）
3. 前端改动跑 `npm run typecheck` 与 `npm run lint`
4. 涉及接口的改动同步更新 `docs/swagger.yaml` / `docs/swagger.json`
5. 行为变更在 `CHANGELOG.md` 追加条目

## 规范

- **单文件行数**：警告 250 行 / 限制 300 行；测试文件警告 300 / 限制 500，
  超限请**拆分成独立文件**，不要用白名单绕过
- **后端分层**：`handler → service → repository → model`，数据结构统一放 `internal/model`
- **不引入自助注册**：账号只能由管理员在后台创建
- **保留既有约定**：遗留的 `nging_*` 表名（config / task / user / oauth 四个兼容模型）与 OAuth2 标识 `nging` 不要改；面板自身会话 Cookie 为 `gopanel_session`
- **版权头**：原作者行必须保留（AGPL 要求）

## 文档

- 官网与文档站源码在 `frontend/vitepress/`，随代码一起提交
- 仓库内开发文档在 `docs/`
- 长期约定沉淀在 `.codebuddy/memory/MEMORY.md`

## 相关

- [开发指引](/developer)
- [技术栈](/reference/tech-stack)
