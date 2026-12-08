package service

import (
	"os"
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak（包级入口）：本包起后台同步（syncRepoQuietly）、运行时探测与已安装
// 列表的并发补发布信息（fillInstalledTargetMeta 的限流 goroutine）、镜像更新检测的
// 后台任务（refreshStoreDockerUpdate）等一次性协程，测试结束后残留会让测试失败，
// 而不是留到线上再排查。
// 商店仓库的浅克隆走 go-git 同步 API，不额外起常驻协程；同步只读仓库清单、
// 不再逐应用探测最新版本；应用并发拉取在 fetchStoreAppsConcurrently 内
// wg.Wait 后返回，checkInstalledUpdates 的批量检测同样等待全部 worker 结束后
// 再返回；GitHub 加速的节点测速、双路竞速与站点健康巡检 / 异步单站探测分别
// 用 wg.Wait、结果通道与 WaitAsync 收齐所有 goroutine 后才返回，均不会残留。
// 原生安装包（deb / rpm）的安装、启动与卸载沿用同一任务引擎与下载链路，
// 只增加同步的包管理命令步骤，未引入新的常驻或后台协程。
func TestMain(m *testing.M) {
	// 商店单测只渲染计划、不真正调用容器运行时；固定 Docker 端点，
	// 避免宿主上同时装了 Kiri / Podman 时 ResolveEndpoint 因多引擎歧义失败。
	_ = os.Setenv(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	goleak.VerifyTestMain(m,
		// database 服务的终端会话清理循环（init 启动的进程级常驻单例），
		// 本包测试经 database 服务初始化间接拉起，不属于本包泄漏。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
		// 测试里发起的 http 请求（制品库 tag / 平台 tag 探测桩）残留的
		// 请求取消协程，随连接关闭自然退出，与本包业务 goroutine 无关。
		goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
		// 测试库连接池的内部清理/补充协程，随库关闭退出。
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionCleaner"),
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionOpener"),
	)
}
