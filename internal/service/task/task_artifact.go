// task_artifact.go 任务产物在查询层的展示与删除：只把过期时间返回前端，
// 不暴露服务端绝对路径；删除任务时顺带回收文件。
package task

import (
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/imageexport"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// fillArtifactExpiry 按文件 mtime + 当前保留策略计算产物过期时间。
// 文件已被清理时保持 0，前端据此隐藏下载入口。
func fillArtifactExpiry(rows ...*taskdata.Task) {
	for _, m := range rows {
		if m == nil || strings.Compare(m.ArtifactPath, ``) == 0 {
			continue
		}
		if expires := imageexport.ExpiresAt(m.ArtifactPath); !expires.IsZero() {
			m.ArtifactExpiresAt = util.ToUint(expires.Unix())
		}
	}
}

// removeArtifact 删除任务产物（不存在不算错误）。
func removeArtifact(m *taskdata.Task) {
	if m == nil || strings.Compare(m.ArtifactPath, ``) == 0 {
		return
	}
	if !imageexport.Contains(m.ArtifactPath) {
		logger.Warn(`拒绝删除非镜像导出目录中的产物`, zap.String(`id`, m.Id), zap.String(`path`, m.ArtifactPath))
		return
	}
	if err := os.Remove(m.ArtifactPath); err != nil && !os.IsNotExist(err) {
		logger.Warn(`删除任务产物失败`, zap.String(`id`, m.Id), zap.String(`path`, m.ArtifactPath), zap.Error(err))
	}
}
