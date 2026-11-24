# 远程桌面「连接参数」配置入口可见性修复 — 规格

## 问题

用户在远程桌面页面（`/manager/desktop`）看不到「连接参数」配置入口（含 VNC 口令设置/重置）。

## 根因（已确认）

代码入口本身正确，问题出在**部署的二进制过旧**：

- 入口代码：[frontend/management/src/views/Desktop/index.tsx](file:///vdb/git/cnb/liumou178/GoPanel/frontend/management/src/views/Desktop/index.tsx#L137-L144) hero 操作区「连接参数」按钮（`SlidersOutlined`），点击打开 [ConnectionConfigModal.tsx](file:///vdb/git/cnb/liumou178/GoPanel/frontend/management/src/views/Desktop/ConnectionConfigModal.tsx)（含 VNC 口令 + 重置按钮）。
- 前端产物经 `go:embed` 编译进二进制（[frontend_assets.go](file:///vdb/git/cnb/liumou178/GoPanel/internal/handler/frontend/frontend_assets.go)），前端改动必须重新编译部署。
- 线上 `gopanel.service`（12395 端口）此前运行 10 月 26 日构建的 `/opt/gopanel/GoPanel`，嵌入旧前端 `index-C0tdQ5YS.js` / `Desktop-ByQHmMjN.js`，**不含「连接参数」**。

## 已完成的变更与部署

1. 新二进制 `go build` 成功：`/tmp/GoPanel-new`（204MB，11 月 24 日构建），嵌入最新前端 `index-1mOkgIe7.js` / `Desktop-DbWN1hwH.js`。
2. 部署：旧二进制备份为 `/opt/gopanel/GoPanel.bak-20261026`，替换后 `systemctl restart gopanel`，服务 `active`。
3. 部署验证（curl 实证）：
   - `https://127.0.0.1:12395/` 引用 `index-1mOkgIe7.js`（hash 已从 `index-C0tdQ5YS.js` 更新）；
   - `assets/Desktop-DbWN1hwH.js` HTTP 200 且包含「连接参数」文案。

## 剩余验证步骤（待执行）

浏览器 UI 实测被自动化环境的自签 TLS 证书拦截（12395 仅 HTTPS，纯 HTTP 返回 400）。两个方案：

- **方案 A（推荐）**：用户在自己浏览器强刷（Ctrl+F5）打开远程桌面页面确认「连接参数」按钮与弹窗（VNC 口令 + 重置）可见。
- **方案 B**：本地起一个 HTTP→HTTPS 反向代理（禁用证书校验），经 `http://localhost:<port>` 用浏览器自动化验证；登录环节需用户接管。

## 验收标准

1. 远程桌面页面 hero 区可见「连接参数」按钮；
2. 点击打开标题为「连接参数」的弹窗；
3. 弹窗含「VNC 口令」字段与「重置」按钮，可设置/重置口令。

## 影响面

- 仅二进制替换 + 服务重启，无代码/配置变更；数据目录 `/opt/gopanel/data` 未改动；
- 回滚：`systemctl stop gopanel && cp /opt/gopanel/GoPanel.bak-20261026 /opt/gopanel/GoPanel && systemctl start gopanel`。
