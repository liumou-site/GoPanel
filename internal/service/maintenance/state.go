// Package maintenance 进程内维护模式开关。
//
// 全量资产包导入会整库覆盖当前 SQLite 文件，覆盖期间及完成后（需重启生效前）
// 必须阻止新的写请求进入，避免请求写入旧连接/旧文件造成数据撕裂。
package maintenance

import "sync/atomic"

var active atomic.Bool

// Set 设置维护模式。
func Set(on bool) { active.Store(on) }

// Active 是否处于维护模式。
func Active() bool { return active.Load() }
