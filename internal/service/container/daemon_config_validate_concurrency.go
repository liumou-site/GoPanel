// daemon_config_validate_concurrency.go max-concurrent-downloads 的取值区间校验。
//
// 实测（隔离 daemon 冷拉 library/python:3.11，7 层 / 391MB，同一镜像站）：
//
//	默认 3 ≈ 19.0s；8 ≈ 15.0s；16 ≈ 13.7s；32 ≈ 13.3s（基本饱和）
//
// 层数越多收益越明显；超过 16 后主要只是增加连接与内存开销，因此把可调区间
// 定为 1~32，推荐 8。0 表示未配置，跟随 Docker 默认（3）。
package container

const (
	// minConcurrentDownloads、maxConcurrentDownloads 面板允许的取值区间。
	minConcurrentDownloads = 1
	maxConcurrentDownloads = 32
	// defaultConcurrentDownloads 推荐值（Docker 默认 3 偏保守，8 已能明显提速）
	defaultConcurrentDownloads = 8
)

// validateConcurrentDownloads 校验最大并行下载数：0 表示未配置（跟随 Docker
// 默认），其余必须在 1~32 之间。超出范围会让 dockerd 拒绝启动，这里提前拦下。
func validateConcurrentDownloads(n int) error {
	if n == 0 {
		return nil
	}
	if n < minConcurrentDownloads || n > maxConcurrentDownloads {
		return invalidError(`max-concurrent-downloads 需在 %d~%d 之间（留空表示跟随 Docker 默认 3，推荐 %d）: %d`,
			minConcurrentDownloads, maxConcurrentDownloads, defaultConcurrentDownloads, n)
	}
	return nil
}
