# 任务清单

1. [x] 确认配置入口在远程桌面页面的代码挂载点（index.tsx hero 区 + ConnectionConfigModal）
2. [x] 重建并部署新二进制到 gopanel.service（备份 → 替换 → 重启，线上 hash 已更新）
3. [x] 以生产模式重建前端并重新部署（修复 dev 模式构建导致页面卡 loading）
4. [x] Playwright 验证远程桌面页面可见连接参数/VNC 口令入口（PASS-1 按钮可见 / PASS-2 弹窗含 VNC 口令与重置）
5. [x] 恢复管理员原密码哈希并清理临时验证工具
