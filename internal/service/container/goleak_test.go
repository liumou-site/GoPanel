package container

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包拉取链路按站点并发起协程、镜像源后台刷新、
// 概览缓存的启动预热（基础快照 + 异步补齐磁盘占用）、显式失效与 60 秒后台刷新、
// 镜像导出任务的流式写盘与进度收尾（含 image_sync_task.go 的 copyErr 接收）、
// 编排项目按引擎并发聚合（compose_engine.go）、首页容器引擎统计并发采集（aggregate_counts.go）、
// 容器文件上传的 tar 流管道（container_files.go）等都会起 goroutine，测试结束后残留的 goroutine
// 会让本包测试直接失败，
// 而不是留到线上靠 pprof 排查。
// 伪引擎（fake_engine_test.go）与 info_cache 并发测试另外按测试粒度
// goleak.VerifyNone 断言各自不留协程。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
