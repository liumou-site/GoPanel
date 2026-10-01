# 原项目（nging） vs React SPA 菜单与页面差异对比报告

> 生成时间：2026-09-10
> 原项目：Go + HTML 模板（template/backend/，132 个模板）
> React 项目：React 18 + Ant Design + React Router（frontend/management/）
> 菜单权威来源：原项目 `application/handler/**/navigate*.go`；React `src/router/menu.tsx`

---

## 一、原项目完整菜单结构

### 1.1 顶部导航（TopNavigate）

#### 一级菜单：设置（manager）— icon: gear

| 序号 | 菜单名 | Action（URL） | Display | 权限组 | 对应模板 |
|---|---|---|---|---|---|
| 1 | 系统设置 | `settings` | ✅ 显示 | — | manager/settings.html |
| 2 | 元数据 | `kv` | ✅ 显示 | — | manager/kv.html |
| 3 | 添加元数据 | `kv_add` | ❌ 隐藏 | — | manager/kv_edit.html |
| 4 | 修改元数据 | `kv_edit` | ❌ 隐藏 | — | manager/kv_edit.html |
| 5 | 删除元数据 | `kv_delete` | ❌ 隐藏 | — | 无（AJAX） |
| 6 | 告警通知 | `alert_recipient` | ✅ 显示 | — | manager/alert_recipient.html |
| 7 | 添加告警通知账号 | `alert_recipient_add` | ❌ 隐藏 | — | manager/alert_recipient_edit.html |
| 8 | 修改告警通知账号 | `alert_recipient_edit` | ❌ 隐藏 | — | manager/alert_recipient_edit.html |
| 9 | 删除告警通知账号 | `alert_recipient_delete` | ❌ 隐藏 | — | 无（AJAX） |
| 10 | 告警通知专题 | `alert_topic` | ❌ 隐藏 | — | manager/alert_topic.html |
| 11 | 关联收信账号 | `alert_topic_add` | ❌ 隐藏 | — | 无（AJAX） |
| 12 | 修改收信账号 | `alert_topic_edit` | ❌ 隐藏 | — | 无（AJAX） |
| 13 | 取消关联收信账号 | `alert_topic_delete` | ❌ 隐藏 | — | 无（AJAX） |
| 14 | 测试发送告警通知 | `alert_recipient_test` | ❌ 隐藏 | — | 无（AJAX） |
| 15 | 用户管理 | `user` | ✅ 显示 | admin | manager/user.html |
| 16 | 添加用户 | `user_add` | ❌ 隐藏 | admin | manager/user_edit.html |
| 17 | 修改用户 | `user_edit` | ❌ 隐藏 | admin | manager/user_edit.html |
| 18 | 删除用户 | `user_delete` | ❌ 隐藏 | admin | 无（AJAX） |
| 19 | 踢下线 | `user_kick` | ❌ 隐藏 | admin | 无（AJAX） |
| 20 | 角色管理 | `role` | ✅ 显示 | admin | manager/role.html |
| 21 | 添加角色 | `role_add` | ❌ 隐藏 | admin | manager/role_edit.html |
| 22 | 修改角色 | `role_edit` | ❌ 隐藏 | admin | manager/role_edit.html |
| 23 | 删除角色 | `role_delete` | ❌ 隐藏 | admin | 无（AJAX） |
| 24 | 登录日志 | `login_log` | ✅ 显示 | admin | manager/login_log.html |
| 25 | 删除登录日志 | `login_log_delete` | ❌ 隐藏 | admin | 无（AJAX） |
| 26 | 邀请码 | `invitation` | ✅ 显示 | admin | manager/invitation.html |
| 27 | 添加邀请码 | `invitation_add` | ❌ 隐藏 | admin | manager/invitation_edit.html |
| 28 | 修改邀请码 | `invitation_edit` | ❌ 隐藏 | admin | manager/invitation_edit.html |
| 29 | 删除邀请码 | `invitation_delete` | ❌ 隐藏 | admin | 无（AJAX） |
| 30 | 验证码 | `verification` | ✅ 显示 | admin | manager/verification.html |
| 31 | 删除验证码 | `verification_delete` | ❌ 隐藏 | admin | 无（AJAX） |
| 32 | 上传图片 | `upload` | ❌ 隐藏 | admin | 无（AJAX/组件） |
| 33 | 本地附件 | `uploaded/file` | ✅ 显示 | file | manager/uploaded_file.html |
| 34 | 合并文件 | `uploaded/merged` | ❌ 隐藏 | file | 无（AJAX） |
| 35 | 分片文件 | `uploaded/chunk` | ❌ 隐藏 | file | 无（AJAX） |
| 36 | 清理缓存 | `clear_cache` | ✅ 显示 | cache | 无（AJAX，Target:ajax） |
| 37 | 重载环境变量 | `reload_env` | ✅ 显示 | cache | 无（AJAX，Target:ajax） |
| 38 | 后台OAuth应用 | `oauth_app/index` | ✅ 显示 | — | manager/oauth_app/index.html |
| 39 | 添加后台OAuth应用 | `oauth_app/add` | ❌ 隐藏 | admin | manager/oauth_app/edit.html |
| 40 | 修改后台OAuth应用 | `oauth_app/edit/:id` | ❌ 隐藏 | admin | manager/oauth_app/edit.html |
| 41 | 删除后台OAuth应用 | `oauth_app/delete/:id` | ❌ 隐藏 | admin | 无（AJAX） |
| 42 | 软件升级 | `upgrade` | ❌ 隐藏 | — | manager/upgrade.html |
| 43 | 日志浏览 | `/log/:category` | ❌ 隐藏 | — | 无（动态渲染） |
| 44 | 附件管理 | `file/list` | ✅ 显示 | file | manager/file/list.html |
| 45 | 删除附件 | `file/delete/:id` | ❌ 隐藏 | file | 无（AJAX） |

#### 一级菜单：工具箱（tool）— icon: suitcase

| 序号 | 菜单名 | Action（URL） | Display | 对应模板 |
|---|---|---|---|---|
| 1 | IP归属地 | `ip` | ✅ 显示 | tool/ip.html |
| 2 | Base64解码 | `base64` | ✅ 显示 | tool/codec.html |
| 3 | URL解码 | `url` | ✅ 显示 | tool/codec.html |
| 4 | 时间戳转换 | `timestamp` | ✅ 显示 | tool/timestamp.html |
| 5 | 正则表达式测试 | `regexp_test` | ✅ 显示 | tool/regexp_test.html |
| 6 | 附件网址替换 | `replaceurl` | ✅ 显示 | tool/replaceurl.html |
| 7 | 生成密码 | `gen_password` | ✅ 显示 | 无（AJAX，Target:ajax） |

### 1.2 左侧导航（LeftNavigate）

#### 一级菜单：计划任务（task）— icon: clock-o

| 序号 | 菜单名 | Action（URL） | Display | 对应模板 |
|---|---|---|---|---|
| 1 | 任务管理 | `index` | ✅ 显示 | task/index.html |
| 2 | 新建任务 | `add` | ✅ 显示 | task/edit.html |
| 3 | 分组管理 | `group` | ✅ 显示 | task/group.html |
| 4 | 添加分组 | `group_add` | ✅ 显示 | task/group_edit.html |
| 5 | 测试邮件 | `email_test` | ✅ 显示 | task/email_test.html |
| 6 | 修改任务 | `edit` | ❌ 隐藏 | task/edit.html |
| 7 | 删除任务 | `delete` | ❌ 隐藏 | 无（AJAX） |
| 8 | 启动任务 | `start` | ❌ 隐藏 | 无（AJAX） |
| 9 | 暂停任务 | `pause` | ❌ 隐藏 | 无（AJAX） |
| 10 | 立即执行任务 | `run` | ❌ 隐藏 | 无（AJAX） |
| 11 | 退出任务 | `exit` | ❌ 隐藏 | 无（AJAX） |
| 12 | 启动历史任务 | `start_history` | ❌ 隐藏 | 无（AJAX） |
| 13 | 修改分组 | `group_edit` | ❌ 隐藏 | task/group_edit.html |
| 14 | 删除分组 | `group_delete` | ❌ 隐藏 | 无（AJAX） |
| 15 | 日志列表 | `log` | ❌ 隐藏 | task/log.html |
| 16 | 日志详情 | `log_view/:id` | ❌ 隐藏 | task/log_view.html |
| 17 | 删除日志 | `log_delete` | ❌ 隐藏 | 无（AJAX） |

#### 一级菜单：云服务（cloud）— icon: cloud

| 序号 | 菜单名 | Action（URL） | Display | 对应模板 |
|---|---|---|---|---|
| 1 | 云存储账号 | `storage` | ✅ 显示 | cloud/storage.html |
| 2 | 添加账号 | `storage_add` | ✅ 显示 | cloud/storage_edit.html |
| 3 | 修改账号 | `storage_edit` | ❌ 隐藏 | cloud/storage_edit.html |
| 4 | 删除账号 | `storage_delete` | ❌ 隐藏 | 无（AJAX） |
| 5 | 云存储文件管理 | `storage_file` | ❌ 隐藏 | cloud/storage_file.html |
| 6 | 文件备份 | `backup` | ✅ 显示 | cloud/backup.html |
| 7 | 添加备份配置 | `backup_add` | ❌ 隐藏 | cloud/backup_edit.html |
| 8 | 修改备份配置 | `backup_edit` | ❌ 隐藏 | cloud/backup_edit.html |
| 9 | 删除备份配置 | `backup_delete` | ❌ 隐藏 | 无（AJAX） |
| 10 | 启动备份任务 | `backup_start` | ❌ 隐藏 | 无（AJAX） |
| 11 | 停止备份任务 | `backup_stop` | ❌ 隐藏 | 无（AJAX） |
| 12 | 恢复备份文件 | `backup_restore` | ❌ 隐藏 | cloud/backup_restore.html |
| 13 | 云备份日志列表 | `backup_log` | ❌ 隐藏 | cloud/backup_log.html |
| 14 | 云备份日志删除 | `backup_log_delete` | ❌ 隐藏 | 无（AJAX） |

### 1.3 个人中心（/user 路由，非导航菜单）

| 页面 | URL | 对应模板 |
|---|---|---|
| 修改个人资料 | `/user/edit` | user/edit.html |
| 修改密码 | `/user/password` | user/password.html |
| 绑定两步验证 | `/user/gauth_bind` | gauth/bind.html |
| OAuth账号绑定 | `/user/oauth` | user/oauth.html |
| OAuth账号解绑 | `/user/oauth_delete/:id` | 无（AJAX） |
| 主题切换 | `/user/theme/switch` | 无（AJAX） |

### 1.4 特殊页面

| 页面 | URL | 对应模板 |
|---|---|---|
| 登录 | `/login` | login.html |
| 注册 | `/register` | register.html |
| 安装向导 | `/setup` | setup.html |
| 仪表盘/首页 | `/` | index.html |
| OAuth2授权 | `/oauth2/auth` | oauth2server/auth.html |
| 验证码 | `/captcha` | captcha/default/default.html |
| GAuth验证（登录时） | `/gauth/check` | gauth/check.html |
| 错误页 403 | — | error/403.html |
| 错误页 404 | — | error/404.html |
| 错误页 500 | — | error/500.html |
| IP白名单 | `/manager/ip_whitelist` | **无独立模板**（路由存在但不在导航菜单中） |

---

## 二、React 项目完整菜单与路由结构

### 2.1 menu.tsx 菜单树

| 一级菜单 | 二级菜单 | 路径 |
|---|---|---|
| 仪表盘 | 首页 | /dashboard/index |
| 设置 | 系统设置 | /manager/settings |
| 设置 | IP 白名单 | /manager/ip_whitelist |
| 设置 | 元数据 | /manager/kv |
| 设置 | 告警通知 | /manager/alert_recipient |
| 设置 | 告警专题 | /manager/alert_topic |
| 设置 | 用户管理 | /manager/user |
| 设置 | 角色管理 | /manager/role |
| 设置 | 登录日志 | /manager/login_log |
| 设置 | 邀请码 | /manager/invitation |
| 设置 | 验证码 | /manager/verification |
| 设置 | 本地附件 | /manager/uploaded_file |
| 设置 | OAuth应用 | /manager/oauth_app |
| 设置 | 软件升级 | /manager/upgrade |
| 设置 | 日志浏览 | /manager/log |
| 任务 | 任务列表 | /task/index |
| 任务 | 任务分组 | /task/group |
| 任务 | 任务日志 | /task/log |
| 任务 | 邮件测试 | /task/email_test |
| 云服务 | 备份管理 | /cloud/backup |
| 云服务 | 存储管理 | /cloud/storage |
| 文件管理 | 文件浏览器 | /filemanager/index |
| 工具箱 | 编解码 | /tool/codec |
| 工具箱 | IP查询 | /tool/ip |
| 工具箱 | 时间戳 | /tool/timestamp |
| 工具箱 | 正则测试 | /tool/regexp_test |
| 工具箱 | URL替换 | /tool/replaceurl |
| 个人中心 | 个人资料 | /user/edit |
| 个人中心 | 修改密码 | /user/password |
| 个人中心 | OAuth绑定 | /user/oauth |
| 二次验证 | 绑定GAuth | /gauth/bind |
| 二次验证 | 验证GAuth | /gauth/check |

### 2.2 router/index.tsx 全部路由

**公开页面（7个）：** /login, /register, /setup, /oauth2/auth, /captcha, /error/403, /error/404, /error/500

**认证后页面（41个）：**
dashboard/index；manager/settings, ip_whitelist, kv, kv_edit, alert_recipient, alert_recipient_edit, alert_topic, user, user_edit, role, role_edit, login_log, invitation, invitation_edit, verification, uploaded_file, oauth_app, oauth_app_edit, upgrade, log；task/index, edit, group, group_edit, log, log_view, view, email_test；cloud/backup, backup_edit, backup_log, backup_restore, storage, storage_edit, storage_cors, storage_file；filemanager/index；tool/codec, ip, timestamp, regexp_test, replaceurl；user/edit, password, oauth；gauth/bind, check

---

## 三、逐项对比表

### 3.1 仪表盘

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 首页（/） | index.html | Dashboard/Index.tsx | ⚠️ 部分缺失 | 原项目：动态统计卡片（cards）+ 动态区块（blocks）+ 欢迎信息（版本/BUILD/COMMIT/时间）+ 授权信息（license）。React：动态统计卡片 + 欢迎信息（简化）。**缺失：授权信息展示、版本/BUILD/COMMIT 信息、动态 blocks 区块渲染机制** |

### 3.2 设置（manager）

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 系统设置 | manager/settings.html + settings/{base,captcha,log,smtp}.html | manager/Settings.tsx + settings/{BaseTab,CaptchaTab,LogTab,SmtpTab}.tsx | ⚠️ 部分缺失 | 原项目设置组是动态注册的（`getSettings`），可扩展。React 硬编码了 4 个 Tab。React 额外实现了配置导入/导出（原项目有 `/settings/export`、`/settings/import` 路由但无独立页面）。**潜在缺失：动态设置组扩展机制** |
| IP 白名单 | 无独立模板（路由存在） | manager/IpWhitelist.tsx | ✅ 一致（React 新增） | 原项目有 `/manager/ip_whitelist` 路由但**不在导航菜单中**。React 将其加入菜单并实现了完整功能（列表/添加/删除/当前IP显示）。属于 React 端的增强 |
| 元数据 | manager/kv.html | manager/Kv.tsx | ✅ 一致 | 表格列：键/说明、值、类型、排序、时间、操作。搜索、添加、修改、删除均已实现 |
| 添加/修改元数据 | manager/kv_edit.html | manager/KvEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 告警通知 | manager/alert_recipient.html | manager/AlertRecipient.tsx | ✅ 一致 | 表格列：ID、名称、账号、类型、平台、时间、状态（开关）、操作（复制/测试/修改/删除）。全部功能已实现 |
| 添加/修改告警通知 | manager/alert_recipient_edit.html | manager/AlertRecipientEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 告警通知专题 | manager/alert_topic.html（原项目 Display:false 隐藏） | manager/AlertTopic.tsx | ✅ 一致（React 提升为可见菜单） | 原项目中告警专题是隐藏菜单项，需从告警通知页的 bodyNav 进入。React 将其提升为设置下的可见菜单项。功能：专题筛选、收信账号关联、启用状态、删除。**注意：原项目有启用/禁用开关（switch-disabled），React 仅显示状态 Tag，缺少切换开关** |
| 用户管理 | manager/user.html | manager/User.tsx | ✅ 一致 | 表格列：UID、头像、用户名（在线状态）、E-mail、登录时间、登录IP、状态、操作（复制/编辑/踢下线/登录记录/删除）。在线状态筛选已实现 |
| 添加/修改用户 | manager/user_edit.html | manager/UserEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 角色管理 | manager/role.html | manager/Role.tsx | ✅ 一致 | 表格列：ID、角色名、描述、操作（复制/编辑/删除）。已实现 |
| 添加/修改角色 | manager/role_edit.html + role_edit_perm_*.html | manager/RoleEdit.tsx | ⚠️ 部分缺失 | 原项目角色编辑包含：基本信息 + 权限配置（页面权限 perm_page、行为权限 perm_behavior、命令权限 perm_command），权限配置是复杂的树形/列表结构。React 的 RoleEdit 需要确认是否完整实现了三类权限配置 |
| 登录日志 | manager/login_log.html | manager/LoginLog.tsx | ✅ 一致 | 表格列：用户类型、登录名、错误密码、失败信息、认证方式、登录IP、登录地址、UserAgent（展开查看）、登录状态、时间。筛选（成功/失败、用户类型、登录名）、删除30天前日志。已实现 |
| 邀请码 | manager/invitation.html | manager/Invitation.tsx | ✅ 一致 | 表格列：ID、邀请码、有效期、创建时间、使用时间、使用者UID、状态、操作。已实现 |
| 添加/修改邀请码 | manager/invitation_edit.html | manager/InvitationEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 验证码 | manager/verification.html | manager/Verification.tsx | ✅ 一致 | 表格列：ID、验证码、有效期、时间（创建/使用）、使用者、通知（方式/地址）、发送状态、状态、操作（查看内容/删除）。筛选（发送状态/使用状态/发送目标）。已实现 |
| 本地附件 | manager/uploaded_file.html | manager/UploadedFile.tsx | ⚠️ 部分缺失 | **设计差异较大**。原项目是**文件浏览器模式**：目录导航（面包屑）、文件夹/文件列表、上传（拖拽+zip解压）、重命名、编辑文本文件、播放媒体文件、删除。React 是**数据库记录列表模式**：按文件名/所有者/使用状态筛选的表格，带上传按钮。**缺失：目录浏览导航、重命名、文件编辑、媒体播放、zip解压上传** |
| 清理缓存 | 无模板（AJAX action） | ❌ 无对应页面 | ❌ 缺失 | 原项目设置菜单中有"清理缓存"按钮（`/manager/clear_cache`，ajax）。React 菜单和页面中均无此功能 |
| 重载环境变量 | 无模板（AJAX action） | ❌ 无对应页面 | ❌ 缺失 | 原项目设置菜单中有"重载环境变量"按钮（`/manager/reload_env`，ajax）。React 菜单和页面中均无此功能 |
| 后台OAuth应用 | manager/oauth_app/index.html | manager/OAuthApp.tsx | ✅ 一致 | 表格列：ID、状态（开关）、APP ID、站点名称、域名、创建时间、操作（复制/编辑/删除）。已实现 |
| 添加/修改OAuth应用 | manager/oauth_app/edit.html | manager/OAuthAppEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 软件升级 | manager/upgrade.html（原项目 Display:false 隐藏） | manager/Upgrade.tsx | ✅ 一致（React 提升为可见菜单） | 原项目中软件升级是隐藏菜单项。React 将其提升为可见菜单项。功能：上传升级包（.tar.gz/.zip）+ 进度条。**缺失：原项目上传后有自动重启检测机制（makeCheckerForUpgrade），React 仅提示成功** |
| 日志浏览 | 无独立模板（动态渲染 /log/:category） | manager/Log.tsx | ✅ 一致（React 提升为可见菜单） | 原项目中日志浏览是隐藏菜单项。React 实现了日志文件列表 + 内容查看（左右分栏），功能完整 |
| 附件管理（file/list） | manager/file/list.html + list.*.html | ❌ 无对应页面 | ❌ 缺失 | 原项目设置菜单下有独立的"附件管理"（`/manager/file/list`），是基于数据库的附件记录列表（与"本地附件"的文件浏览器不同）。React 无此页面，仅有"本地附件" |
| 合并文件/分片文件 | 无模板（AJAX） | ❌ 无对应页面 | ❌ 缺失 | 原项目有 `uploaded/merged`、`uploaded/chunk` 隐藏路由，用于大文件分片上传管理。React 无对应功能 |

### 3.3 计划任务（task）

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 任务管理 | task/index.html | task/Index.tsx | ✅ 一致 | 顶部工具栏（运行状态/退出任务处理/继续历史任务）、分组筛选、系统命令筛选、表格（ID/任务名/执行时间/任务组/时间信息/运行次数/日志/状态/操作）。操作：启动/暂停/立即执行/日志/复制/修改/删除。全部已实现 |
| 新建任务 | task/edit.html（原项目 Display:true 独立菜单） | task/Edit.tsx | ✅ 一致 | React 复用 Edit 页面处理新增和编辑（通过 URL 参数区分）。原项目有独立的"新建任务"菜单项，React 菜单中无单独"新建任务"，通过任务列表页的"添加任务"按钮进入 |
| 分组管理 | task/group.html | task/Group.tsx | ✅ 一致 | 表格列：ID、组名称、描述、操作（编辑/删除）。已实现 |
| 添加分组 | task/group_edit.html（原项目 Display:true 独立菜单） | task/GroupEdit.tsx | ✅ 一致 | React 复用 GroupEdit 页面。原项目有独立"添加分组"菜单项，React 通过分组列表页按钮进入 |
| 测试邮件 | task/email_test.html | task/EmailTest.tsx | ✅ 一致 | 邮件测试页面已实现 |
| 任务日志 | task/log.html（原项目 Display:false 隐藏） | task/Log.tsx | ✅ 一致（React 提升为可见菜单） | 原项目中任务日志是隐藏菜单项，从任务列表的"日志"按钮进入。React 提升为任务下的可见菜单项。功能：日志列表（ID/启动时间/耗时/输出大小/状态/操作）、按时间清理（一周/一月/一年前）、查看详情。已实现 |
| 任务日志详情 | task/log_view.html | task/LogView.tsx | ✅ 一致 | 日志详情页面已实现 |
| 任务详情/查看 | task/view.html + view_content.html | task/View.tsx | ✅ 一致 | 任务查看页面已实现（路由存在但不在菜单中，与原项目一致） |

### 3.4 云服务（cloud）

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 云存储账号 | cloud/storage.html | cloud/Storage.tsx | ✅ 一致 | 表格列：ID、名称、类型、Bucket、Region、Endpoint、HTTPS、创建/更新时间、操作（CORS配置/复制/连接/修改/删除）。已实现 |
| 添加账号 | cloud/storage_edit.html（原项目 Display:true 独立菜单） | cloud/StorageEdit.tsx | ✅ 一致 | React 复用 StorageEdit 页面。原项目有独立"添加账号"菜单项，React 通过存储列表页按钮进入 |
| 云存储文件管理 | cloud/storage_file.html（原项目 Display:false 隐藏） | cloud/StorageFile.tsx | ✅ 一致 | 云存储文件浏览页面已实现（路由存在但不在菜单中，通过"连接"按钮进入，与原项目一致） |
| CORS规则配置 | cloud/storage_cors.html | cloud/StorageCors.tsx | ✅ 一致 | CORS 配置页面已实现 |
| 文件备份 | cloud/backup.html | cloud/Backup.tsx | ✅ 一致 | 表格列：ID、启用状态（开关）、名称、路径（源路径/云存储）、运行结果、全量备份、文件监控、日志、时间、操作（日志/复制/编辑/删除/恢复）。已实现 |
| 添加/修改备份配置 | cloud/backup_edit.html | cloud/BackupEdit.tsx | ✅ 一致 | 表单页面已实现 |
| 恢复备份文件 | cloud/backup_restore.html（原项目 Display:false 隐藏） | cloud/BackupRestore.tsx | ✅ 一致 | 备份恢复页面已实现 |
| 云备份日志 | cloud/backup_log.html（原项目 Display:false 隐藏） | cloud/BackupLog.tsx | ✅ 一致 | 备份日志页面已实现 |

### 3.5 文件管理（filemanager）

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 文件管理器 | filemanager/file.*.html（来自 webcore 库） | filemanager/Index.tsx | ⚠️ 部分缺失 | 原项目 filemanager 来自 webcore 库，功能包括：目录浏览、上传、新建文件夹/文件、重命名、删除、下载、文本编辑、媒体播放。React 实现了：目录浏览（面包屑）、上传、新建文件夹、新建文件、重命名、删除。**缺失：文件下载、文本文件在线编辑、媒体播放** |

### 3.6 工具箱（tool）

| 原项目菜单 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| IP归属地 | tool/ip.html | tool/Ip.tsx | ✅ 一致 | IP 查询 + 当前主机 IP（LAN/WAN）展示。已实现 |
| Base64解码 | tool/codec.html | tool/Codec.tsx | ✅ 一致（合并增强） | 原项目 Base64 和 URL 解码是两个独立菜单项，共用 codec.html 模板（通过 type 参数区分）。React 合并为一个"编解码"页面，**额外增加了 Hex、MD5、SHA-1/256/512**，功能更强 |
| URL解码 | tool/codec.html | （合并到 Codec.tsx） | ✅ 一致 | 合并到编解码页面 |
| 时间戳转换 | tool/timestamp.html | tool/Timestamp.tsx | ✅ 一致 | 时间戳转换工具已实现 |
| 正则表达式测试 | tool/regexp_test.html | tool/RegexpTest.tsx | ✅ 一致 | 正则测试工具已实现 |
| 附件网址替换 | tool/replaceurl.html | tool/ReplaceUrl.tsx | ✅ 一致 | URL 替换工具已实现 |
| 生成密码 | 无模板（AJAX action） | ❌ 无对应页面 | ❌ 缺失 | 原项目工具箱中有"生成密码"功能（`/tool/gen_password`，ajax）。React 无此功能 |

### 3.7 个人中心（user）

| 原项目页面 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 修改个人资料 | user/edit.html | user/Edit.tsx + components/ProfileForm.tsx | ⚠️ 部分缺失 | 原项目：头像上传+裁剪（JCrop）、UID/用户名（只读）、Email、手机号、修改密码（勾选展开）、密码验证（旧密码）、两步验证（如需）、性别选择、SM2 加密提交。React：个人资料 Tab 页。**需确认：头像上传裁剪、SM2 加密、性别字段是否完整实现**。React 将个人资料/修改密码/OAuth绑定整合为 Tab，原项目是独立页面 + bodyNav 导航 |
| 修改密码 | user/password.html | user/Password.tsx + components/PasswordForm.tsx | ⚠️ 部分缺失 | 原项目：新密码、确认密码、旧密码验证、两步验证（如需）、SM2 加密。React：独立页面 + Tab 内表单。**需确认 SM2 加密和两步验证字段** |
| OAuth账号绑定 | user/oauth.html | user/OAuth.tsx + components/OAuthList.tsx | ✅ 一致 | OAuth 绑定列表 + 解绑功能已实现 |
| 绑定两步验证 | gauth/bind.html（路由 /user/gauth_bind） | gauth/Bind.tsx | ✅ 一致（菜单结构调整） | 原项目通过 /user/gauth_bind 访问，在个人中心 bodyNav 中。React 提升为独立一级菜单"二次验证"。功能：二维码/密钥展示、验证码验证绑定、解绑、前置条件勾选。已实现 |
| 主题切换 | 无模板（AJAX） | ❌ 无对应功能 | ❌ 缺失 | 原项目有 `/user/theme/switch` 路由用于切换主题。React 无主题切换功能 |

### 3.8 特殊页面

| 原项目页面 | 原项目模板 | React 页面 | 状态 | 差异说明 |
|---|---|---|---|---|
| 登录 | login.html | Login/index.tsx | ⚠️ 部分缺失 | 原项目：用户名+密码+**图形验证码**（CaptchaForm）+ 记住登录 + **SM2 密码加密** + **OAuth 第三方登录按钮**（oAuthAccounts）+ 登录页自定义按钮（DashboardConfig）。React：用户名+密码+记住登录+注册链接。**缺失：图形验证码、SM2 加密、OAuth 第三方登录入口** |
| 注册 | register.html | Register/index.tsx | ⚠️ 部分缺失 | 原项目注册页包含邀请码、图形验证码等字段。需确认 React Register 是否完整实现 |
| 安装向导 | setup.html | Setup/index.tsx | ⚠️ 部分缺失 | 原项目：2 步向导（数据库信息含类型/主机/用户/密码/库名/字符集 + 管理员信息含用户名/Email/密码/确认/协议同意）+ 安装进度轮询。React：3 步（环境检测/配置数据库/完成），简化了表单。**缺失：数据库字符集选择、管理员 Email、协议同意弹窗、安装进度实时轮询** |
| OAuth2授权 | oauth2server/auth.html | oauth2server/Auth.tsx | ✅ 一致 | 应用信息展示 + 同意/拒绝授权。已实现 |
| 验证码 | captcha/default/default.html | captcha/Default.tsx | ✅ 一致 | 验证码页面已实现 |
| GAuth验证（登录时） | gauth/check.html | gauth/Check.tsx | ✅ 一致 | 登录时两步验证页面。React 提升为"二次验证"菜单下的"验证GAuth"。已实现 |
| 错误页 403 | error/403.html | error/403.tsx | ✅ 一致 | 已实现 |
| 错误页 404 | error/404.html + 404in.html | error/404.tsx | ✅ 一致 | 已实现 |
| 错误页 500 | error/500.html + 500_black.html | error/500.tsx | ✅ 一致 | 已实现 |

---

## 四、缺失页面清单（需要新建的 React 页面）

| 序号 | 原项目功能 | 原项目 URL | 优先级 | 说明 |
|---|---|---|---|---|
| 1 | 清理缓存 | `/manager/clear_cache` | 高 | AJAX 操作，可在设置页加按钮，无需独立页面 |
| 2 | 重载环境变量 | `/manager/reload_env` | 高 | AJAX 操作，可在设置页加按钮，无需独立页面 |
| 3 | 附件管理（数据库记录） | `/manager/file/list` | 中 | 独立的附件数据库记录列表页，与本地附件文件浏览器不同 |
| 4 | 生成密码 | `/tool/gen_password` | 低 | AJAX 操作，可在工具箱加按钮或弹窗 |
| 5 | 合并文件管理 | `/manager/uploaded/merged` | 低 | 大文件分片上传的合并文件管理 |
| 6 | 分片文件管理 | `/manager/uploaded/chunk` | 低 | 大文件分片上传的分片文件管理 |
| 7 | 主题切换 | `/user/theme/switch` | 低 | 前端主题切换功能 |

---

## 五、功能不完整页面清单（需要补充功能的页面）

| 序号 | React 页面 | 缺失功能 | 优先级 |
|---|---|---|---|
| 1 | Dashboard/Index.tsx | 授权信息（license）展示、版本/BUILD/COMMIT 信息、动态 blocks 区块渲染 | 中 |
| 2 | manager/Settings.tsx | 动态设置组扩展机制（当前硬编码 4 个 Tab） | 低 |
| 3 | manager/AlertTopic.tsx | 启用/禁用开关切换（当前仅显示状态 Tag） | 中 |
| 4 | manager/RoleEdit.tsx | 需确认三类权限配置（页面/行为/命令）是否完整实现 | 高 |
| 5 | manager/UploadedFile.tsx | 目录浏览导航、重命名、文件在线编辑、媒体播放、zip解压上传 | 中 |
| 6 | manager/Upgrade.tsx | 升级后自动重启检测机制 | 低 |
| 7 | filemanager/Index.tsx | 文件下载、文本文件在线编辑、媒体播放 | 中 |
| 8 | user/Edit.tsx (ProfileForm) | 头像上传裁剪、SM2 加密提交、性别字段（需确认） | 中 |
| 9 | user/Password.tsx (PasswordForm) | SM2 加密提交、两步验证字段（需确认） | 中 |
| 10 | Login/index.tsx | 图形验证码、SM2 密码加密、OAuth 第三方登录按钮 | 高 |
| 11 | Setup/index.tsx | 数据库字符集选择、管理员 Email、协议同意、安装进度轮询 | 中 |
| 12 | Register/index.tsx | 需确认邀请码、验证码等字段是否完整 | 中 |

---

## 六、菜单缺失项清单（需要在 menu.tsx 中补充或调整的菜单项）

### 6.1 原项目有但 React 菜单中缺失的可见菜单项

| 序号 | 一级菜单 | 二级菜单 | 原项目 Action | 处理建议 |
|---|---|---|---|---|
| 1 | 设置 | 清理缓存 | `clear_cache` | 可在设置页加操作按钮，或加菜单项触发 AJAX |
| 2 | 设置 | 重载环境变量 | `reload_env` | 可在设置页加操作按钮，或加菜单项触发 AJAX |
| 3 | 设置 | 附件管理 | `file/list` | 需新增菜单项和页面 |
| 4 | 工具箱 | 生成密码 | `gen_password` | 可在工具箱加菜单项或弹窗 |

### 6.2 React 菜单中有但原项目导航中没有的项（React 新增/提升）

| 序号 | 一级菜单 | 二级菜单 | 说明 |
|---|---|---|---|
| 1 | 仪表盘 | 首页 | 原项目首页为 `/`，React 独立为 `/dashboard/index` |
| 2 | 设置 | IP 白名单 | 原项目有路由但不在导航菜单，React 新增为可见菜单 |
| 3 | 设置 | 告警专题 | 原项目为隐藏菜单项，React 提升为可见 |
| 4 | 设置 | 软件升级 | 原项目为隐藏菜单项，React 提升为可见 |
| 5 | 设置 | 日志浏览 | 原项目为隐藏菜单项，React 提升为可见 |
| 6 | 任务 | 任务日志 | 原项目为隐藏菜单项，React 提升为可见 |
| 7 | 文件管理 | 文件浏览器 | 原项目 filemanager 来自 webcore 库，React 新增为一级菜单 |
| 8 | 二次验证 | 绑定GAuth | 原项目在 /user/gauth_bind，React 提升为独立一级菜单 |
| 9 | 二次验证 | 验证GAuth | 原项目为登录时的独立页面，React 加入菜单 |

### 6.3 原项目有独立可见菜单但 React 合并/移除的项

| 序号 | 原项目菜单 | React 处理方式 |
|---|---|---|
| 1 | 工具箱 → Base64解码 | 合并到"编解码"页面 |
| 2 | 工具箱 → URL解码 | 合并到"编解码"页面 |
| 3 | 任务 → 新建任务 | 移除独立菜单，通过列表页"添加任务"按钮进入 task/edit |
| 4 | 任务 → 添加分组 | 移除独立菜单，通过列表页"添加分组"按钮进入 task/group_edit |
| 5 | 云服务 → 添加账号 | 移除独立菜单，通过列表页"添加账号"按钮进入 cloud/storage_edit |

---

## 七、统计汇总

### 7.1 菜单统计

| 指标 | 数量 |
|---|---|
| 原项目可见菜单项总数（Display:true） | 28 |
| — 设置域 | 13 |
| — 工具箱域 | 7 |
| — 计划任务域 | 5 |
| — 云服务域 | 3 |
| React 菜单项总数（menu.tsx 中全部二级项） | 32 |
| 原项目有且 React 已实现（✅ 一致） | 22 |
| 原项目有但 React 部分缺失（⚠️） | 4 |
| 原项目有但 React 完全缺失（❌） | 2（清理缓存、重载环境变量为 AJAX 操作；附件管理、生成密码为功能缺失） |
| React 新增/提升的菜单项 | 9 |

### 7.2 页面统计

| 指标 | 数量 |
|---|---|
| 原项目 HTML 模板总数 | 132 |
| — 页面级模板（非布局/组件/分页） | 约 55 |
| React 视图组件总数（.tsx） | 69 |
| — 页面级组件 | 约 42 |
| React 已实现页面对应原项目功能 | 约 38 |
| 原项目有但 React 缺失的独立页面 | 4（附件管理 file/list、清理缓存、重载环境变量、生成密码 — 后三者为 AJAX 无需独立页面） |
| React 功能不完整的页面 | 12 |

### 7.3 路由统计

| 指标 | 数量 |
|---|---|
| 原项目注册路由总数（含 AJAX） | 约 90+ |
| React 注册路由总数 | 49（7 公开 + 41 认证后 + 1 通配） |
| 原项目有但 React 无对应路由的功能 | 清理缓存、重载环境变量、生成密码、附件管理(file/list)、合并文件、分片文件、主题切换 |

---

## 八、关键差异总结

### 8.1 完全缺失的功能（高优先级）

1. **清理缓存 / 重载环境变量** — 原项目设置菜单中的常用运维操作，React 完全缺失
2. **附件管理（file/list）** — 原项目设置下有独立的数据库附件记录管理，React 仅有本地附件文件浏览器
3. **登录页图形验证码 + SM2 加密** — 安全相关功能缺失
4. **角色权限配置** — 需确认 RoleEdit 是否完整实现了页面/行为/命令三类权限

### 8.2 设计理念差异

1. **菜单可见性**：原项目大量使用 `Display:false` 隐藏操作类菜单项（添加/编辑/删除等），仅在列表页通过按钮进入。React 将部分隐藏项（告警专题、软件升级、日志浏览、任务日志）提升为可见菜单，同时将原项目的独立"新建/添加"菜单项合并为列表页按钮
2. **本地附件**：原项目是文件系统浏览器模式，React 改为数据库记录列表模式，功能定位不同
3. **编解码工具**：React 将原项目的 Base64/URL 两个独立页面合并并增强（增加 Hex/MD5/SHA）
4. **个人中心**：原项目是多页面 + bodyNav 导航，React 改为 Tab 单页整合

### 8.3 React 端的增强

1. **IP 白名单** — 原项目仅有路由无菜单，React 完整实现并加入菜单
2. **编解码工具** — 合并并增加了 Hex/MD5/SHA 等算法
3. **配置导入/导出** — 在设置页实现了原项目仅有路由的配置管理功能
4. **日志浏览** — 实现了原项目隐藏的日志文件浏览功能
