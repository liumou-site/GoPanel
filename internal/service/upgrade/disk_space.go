// disk_space.go 升级包落盘前的磁盘空间准入检查。
//
// 为什么要有这一层：升级包是「先落到程序同目录的临时文件 → 解出裸二进制 →
// rename 成 GoPanel.update」。磁盘写满时，写到一半的 ENOSPC 会让升级流程停在
// 一个不上不下的状态（临时文件残留、进度报「写入失败」却不告诉运维到底缺多少），
// 而真正要清理的是分区本身。因此在**写第一个字节之前**就把「要多少、有多少、
// 在哪个目录」说清楚，让运维去清盘，而不是让下载白跑一遍。
//
// 检查口径（两处，都只算「还没落盘的那部分」）：
//
//  1. 下载附件前：需要 Content-Length（压缩包体积）——分块传输拿不到体积时跳过，
//     由解包环节的检查兜底；
//  2. 解包二进制前：需要 tar 头里的原始体积（解压后的裸二进制，通常远大于压缩包）。
//
// 两次都额外预留 diskSpaceReserve：升级完成后老二进制仍以 GoPanel.bak 留在
// 同一分区，面板的日志与指标也在持续写盘，不允许把文件系统写到刚好塞满。
package upgrade

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// diskSpaceReserve 落盘时额外预留的剩余空间（64MB）
const diskSpaceReserve int64 = 64 << 20

// freeDiskSpaceFn 剩余空间取数入口（包级变量供单测注入）
var freeDiskSpaceFn = freeDiskSpace

// ensureDiskSpace 检查 dir 所在文件系统能否再容纳 need 字节（含预留量）。
//
// 体积未知（need<=0）或取不到剩余空间时一律放行：升级路径不该被平台差异挡住，
// 写入阶段的错误仍会如实返回；只有「明确不够」才拦下来。
func ensureDiskSpace(dir string, need int64) error {
	if strings.Compare(dir, ``) == 0 || need <= 0 {
		return nil
	}
	free, err := freeDiskSpaceFn(dir)
	if err != nil {
		logger.UpgradeWarn(`读取磁盘剩余空间失败，跳过空间检查`,
			zap.String(`dir`, dir), zap.Error(err))
		return nil
	}
	required := need + diskSpaceReserve
	if free >= required {
		return nil
	}
	return fmt.Errorf(
		`磁盘剩余空间不足：%s 所在分区剩余 %s，本次升级还需 %s（含 %s 预留），请清理磁盘后重试`,
		dir, formatBytes(free), formatBytes(required), formatBytes(diskSpaceReserve))
}
