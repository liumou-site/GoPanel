# 前端全面重构 — 落地记录

> 依据：[frontend-spec.md](./frontend-spec.md)
> 触发：#175（要求「全部重构，不分批次」）
> 性质：纯结构重构 —— 只调整文件组织与内部拆分，**不改变任何路由 URL、组件对外行为与文案**。

## 1. 结果概览

| 项 | 重构前 | 重构后 |
|---|---|---|
| 超 250 行文件 | 14 个（最高 419） | **0 个** |
| 页面目录形态 | 平铺 `views/manager/*.tsx` + 小写子目录 | `views/<模块>/`（PascalCase + `index.tsx`） |
| 业务 hook 层 | 仅 `hooks/common.ts` | 21 个 `hooks/use<模块>.ts` |
| 接口层 | 含 `api/manager/` 嵌套子目录 | 扁平 `api/<资源>.ts`（仅 `api/client/` 保留） |
| 列定义命名 | `columns.tsx`（小写、无前缀） | `<模块>Columns.tsx` |

闭环验收命令（三条均无输出 / 全绿）：

```bash
npm run typecheck
npm run lint
find src -name '*.ts*' -exec wc -l {} + | awk '$1 > 250'
```

## 2. 全局层重构

- `api/client.ts`（419 行）→ `api/client/`：`token.ts`（令牌与登录路径存储）、`entrance.ts`（安全入口段解析）、`envelope.ts`（两套响应信封解包 + request_id）、`interceptors.ts`（请求/响应拦截器）、`pagination.ts`（分页字段归一化）、`probe.ts`（`/healthz` 可达性探测）；`index.ts` 只做实例装配与对外 API，`@/api/client` 导入路径不变。
- `context/AuthContext.tsx`（272 行）→ `context/auth/`：`entry.ts`（入口/安装状态）、`storage.ts`（token/用户缓存）、`types.ts`、`useEntryState.ts`，`AuthContext.tsx` 降为 149 行编排层。
- `components/AppLayout.tsx`（248 行）→ `components/AppLayout/`：`index.tsx`（布局编排）、`HeaderBar.tsx`（头部栏）、`nav.ts`（菜单树 → 面包屑/分组解析）。

## 3. 模块重构映射

统一迁移规则：`views/manager/<模块>.tsx` → `views/<模块>/index.tsx`；`views/manager/<模块小写>/*` → `views/<模块>/*`；列定义 `columns.tsx` → `<模块>Columns.tsx`；数据逻辑抽到 `hooks/use<模块>.ts`。

| 模块 | 目录 | 新增/拆分的子文件 |
|---|---|---|
| 上游 | `views/Upstream/` | `useUpstream`、`UpstreamColumns`、`UpstreamToolbar`、`upstreamStatus` |
| 反向代理 | `views/ReverseProxy/` | `useProxy`、`ProxyColumns`、`ProxyForm/ProxyDetail/ProxyUpstreamBinder` 迁移 |
| IP 白名单 | `views/IpWhitelist/` | `useIpWhitelist`、`IpWhitelistColumns`、`IpWhitelistToolbar` |
| IP 黑名单 | `views/IpBlacklist/` | `useIpBlacklist`、`IpBlacklistColumns`、`IpBlacklistToolbar` |
| 端口监控 | `views/Port/` | `usePort`、`PortColumns`、`PortFilters`、`PortSummary`、`PortAlerts` |
| SSL 证书 | `views/Certificate/` | `useCertificate`、`CertificateColumns`、`CertificateActions`、`CertificateAcmeFields` |
| 防火墙 | `views/Firewall/` | `useFirewall`、`FirewallStatusCard` |
| Docker | `views/Container/` | `useContainer`、`DockerInfoStats` |
| 主机节点 | `views/HostNodes/` | `useHostNodes`、`HostNodeColumns`、`HostNodesToolbar` |
| SSH | `views/SSH/` | `useSSH`、`SSHStatusCard`、`AddKeyImportForm`、`AddKeyGenerateForm`、`LoginLogColumns`、`LoginLogToolbar` |
| 堡垒机 | `views/Bastion/` | `useBastion`、`BastionColumns`、`BastionToolbar`、`HostFormFields`、`ImportOptionsForm`、`ImportResult`、`BastionStats` |
| 应用商店 | `views/Store/` | `useStore`、`StoreMarket`、`StoreOverview`、`RepoColumns`、`RepoFormModal` |
| DNS | `views/Dns/` | `useDns`、`DnsRecordColumns`、`DnsRecordToolbar`、`DnsRecordEditModal` |
| 安全入口 | `views/SafeEntry/` | `useSafeEntry`、`SafeEntryInfoCard`、`SafeEntryResetCard` |
| 跨域设置 | `views/Cors/` | `useCors`、`CorsAlerts` |
| 服务管理 | `views/Services/` | `useServices`、`ServiceActions`、`ServiceStateTag`、`ServicesAlerts` |
| 系统升级 | `views/Upgrade/` | `useUpgrade`、`UpgradeCheckCard`、`UpgradeUploadCard` |
| 仪表盘 | `views/Dashboard/` | `Index.tsx` → `index.tsx` |
| 登录 | `views/Login/` | `useCaptcha`、`useLogin`、`components/EntranceBlocked`、`LoginCaptchaField`、`OAuthButtons` |
| 安装向导 | `views/Setup/` | `useSetupInstall`、`components/AdminForm`、`DatabaseStep`、`InstallProgress` |
| 用户密码 | `views/User/` | `user/Password.tsx` → `User/UserPassword.tsx` |
| 验证码 | `views/Captcha/` | `captcha/Default.tsx` → `Captcha/CaptchaDefault.tsx` |
| 错误页 | `views/Error/` | `error/{403,404,500,SafeEntry}.tsx` → `Error/Error*.tsx` |

接口层：`api/manager/{ip_whitelist,ip_blacklist,safe_entry,cors,upstream,proxy,config_path,config_sync}.ts` 上移到扁平 `api/<资源>.ts`；`api/manager/index.ts` 仅做透传，`@/api/manager` 导入路径保持可用。

## 4. 保持不变

- 路由 URL 与 `router/index.tsx` 的路由表结构：仅 lazy import 路径变化；
- 所有组件对外 props、交互流程、提示文案；
- `src/types/**` 的既有嵌套约定（未做调整）；
- 各模块 CSS 类名与样式规则（仅文件位置随模块目录迁移）。

## 5. 复核说明

`npm run build:default` 构建通过。行为等价性靠「只搬动与拆分、不改逻辑」+ 类型检查保证；
建议合入后在测试环境按各模块菜单走一遍冒烟（重点：堡垒机终端、SSH 密钥与日志、应用商店安装、安装向导）。
