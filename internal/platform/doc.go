// Package platform 提供与业务正交的平台能力。
//
// 子包（每子包一个职责）：
//   - cron：任务调度（robfig/cron/v3）
//   - upload：上传（minio-go，本地/远端统一）
//   - file：文件管理
//   - notice：通知中心（WebSocket 推送）
//   - settings：设置服务（表驱动）
//   - backup：备份编排
//   - ssl：证书申请与续签（certmagic）
//
// 替换对象：webcore library 下对应能力（阶段 2 逐项落地）。
package platform
