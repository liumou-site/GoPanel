// system.go Docker 引擎系统信息与日志清洗工具。
package container

import (
	"fmt"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// SystemInfo Docker 系统信息（概览页用）。
type SystemInfo struct {
	Version    string `json:"version"`     // Docker 引擎版本
	APIVersion string `json:"api_version"` // API 版本
	OS         string `json:"os"`          // 操作系统类型
	Arch       string `json:"arch"`        // 系统架构
	// 容器状态分布
	ContainersTotal   int `json:"containers_total"`   // 容器总数
	ContainersRunning int `json:"containers_running"` // 运行中容器数
	ContainersPaused  int `json:"containers_paused"`  // 暂停容器数
	ContainersStopped int `json:"containers_stopped"` // 已停止容器数
	// 资源计数
	Images   int `json:"images"`   // 镜像数
	Networks int `json:"networks"` // 网络数
	Volumes  int `json:"volumes"`  // 卷数
	// 引擎配置
	CgroupDriver  string `json:"cgroup_driver"`   // cgroup 驱动
	DockerRootDir string `json:"docker_root_dir"` // Docker 数据根目录
	StorageDriver string `json:"storage_driver"`  // 存储驱动
	// 磁盘占用（字节）
	ImagesSize     int64 `json:"images_size"`      // 镜像层真实占用（分层存储去重后的内容库占用）
	ContainersSize int64 `json:"containers_size"`  // 容器可写层磁盘占用
	VolumesSize    int64 `json:"volumes_size"`     // 卷磁盘占用
	BuildCacheSize int64 `json:"build_cache_size"` // 构建缓存磁盘占用
	// CollectedAt 动态数据最近一次采集时间（毫秒），前端据此展示「更新于」。
	CollectedAt int64 `json:"collected_at"`
}

// ResourceCounts Docker 资源计数（首页统计用）。
type ResourceCounts struct {
	Containers        int // 容器总数
	ContainersRunning int // 运行中容器数
	Images            int // 镜像数量
}

// Counts 从概览缓存读取容器 / 镜像计数（不再额外发起一次引擎 Info 调用）。
func (s *Service) Counts() (*ResourceCounts, error) {
	info, err := s.Info()
	if err != nil {
		return nil, err
	}
	// 缓存快照缺失时 Info 会返回可处置错误；这里再兜一层，避免上层拿到 nil 直接解引用。
	if info == nil {
		return nil, fmt.Errorf(`概览快照缺失`)
	}
	return &ResourceCounts{
		Containers:        info.ContainersTotal,
		ContainersRunning: info.ContainersRunning,
		Images:            info.Images,
	}, nil
}

// collectSystemInfo 采集一次完整概览：基础字段 + 磁盘占用。
//
// 分两步实现的原因：`docker system df` 要遍历数据根统计层大小，镜像/卷多时
// 单次可能耗掉几十秒甚至逼近 spaceTimeout。启动预热会先发布 collectSystemBaseInfo
// 的结果，让前端首次打开概览立即有数，再补齐磁盘占用（见 WarmStart）。
func (s *Service) collectSystemInfo(static *SystemInfo) (*SystemInfo, error) {
	out, err := s.collectSystemBaseInfo(static)
	if err != nil {
		return nil, err
	}
	s.fillDiskUsage(out)
	return out, nil
}

// collectSystemBaseInfo 快速采集：ServerVersion（仅静态缓存缺失时）+ Info + 网络数。
//
// 这几项都走轻量接口（引擎本地查询，毫秒级），不含需要遍历数据根的慢查询，
// 因此可以作为概览的「第一份可用快照」先行发布。
func (s *Service) collectSystemBaseInfo(static *SystemInfo) (*SystemInfo, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	var version, apiVersion string
	if static == nil {
		ver, verr := cli.ServerVersion(ctx, client.ServerVersionOptions{})
		if verr != nil {
			logger.Error(`查询 Docker 版本失败`, zap.Error(verr))
			return nil, verr
		}
		version, apiVersion = ver.Version, ver.APIVersion
	} else {
		version, apiVersion = static.Version, static.APIVersion
	}
	engine, err := cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		logger.Error(`查询 Docker 信息失败`, zap.Error(err))
		return nil, err
	}
	ei := engine.Info

	out := &SystemInfo{
		Version:           version,
		APIVersion:        apiVersion,
		OS:                ei.OSType,
		Arch:              ei.Architecture,
		ContainersTotal:   ei.Containers,
		ContainersRunning: ei.ContainersRunning,
		ContainersPaused:  ei.ContainersPaused,
		ContainersStopped: ei.ContainersStopped,
		Images:            ei.Images,
		CgroupDriver:      ei.CgroupDriver,
		DockerRootDir:     ei.DockerRootDir,
		StorageDriver:     ei.Driver,
	}

	// 网络数单独查：网络接口同样只读元数据，跟基础字段共用一个 30s context。
	if nets, err := cli.NetworkList(ctx, client.NetworkListOptions{}); err == nil {
		out.Networks = len(nets.Items)
	} else {
		logger.Warn(`查询 Docker 网络列表失败，概览网络数将显示为 0`, zap.Error(err))
	}
	return out, nil
}

// fillDiskUsage 原地补齐磁盘占用与卷数量（慢查询），失败时只告警、不改写已采到的字段。
//
// 口径提醒（与 ISSUE #140 一致）：Images.TotalSize 是层内容库的占用 —— 镜像分层
// 存储，同一层只存一份，多个镜像共用也只计一次，这才是「镜像一共占了多大盘」；
// Σ各镜像累计大小（docker images 的 SIZE 相加）含共享层、会明显高估，不在概览页
// 出现（镜像列表逐条的 SIZE 仍是累计大小，口径与 docker CLI 一致）。
//
// 为什么单独拆一步：system df 要遍历数据根统计层大小，比普通查询慢得多（见
// spaceTimeout 注释），不能与基础查询共用 30s context —— 否则镜像/层数多时必然
// 超时，磁盘占用与卷数量全部静默归 0（概览页「数据一直是 0」的根因）。它只在
// 后台刷新 / 显式刷新 / 启动预热里执行，不随每次概览请求执行。
func (s *Service) fillDiskUsage(out *SystemInfo) {
	if out == nil {
		return
	}
	cli, err := s.Client()
	if err != nil {
		logger.Warn(`补齐 Docker 磁盘占用失败：连接引擎失败`, zap.Error(err))
		return
	}
	sctx, scancel := withTimeout(spaceTimeout)
	defer scancel()
	du, derr := cli.DiskUsage(sctx, client.DiskUsageOptions{})
	if derr == nil {
		out.ImagesSize = du.Images.TotalSize
		out.ContainersSize = du.Containers.TotalSize
		out.VolumesSize = du.Volumes.TotalSize
		out.Volumes = int(du.Volumes.TotalCount)
		out.BuildCacheSize = du.BuildCache.TotalSize
		return
	}
	logger.Warn(`查询 Docker 磁盘占用失败，概览磁盘占用将显示为 0`, zap.Error(derr))
	// 磁盘扫描失败时退回卷列表：至少把卷数量拿出来，不必等下一轮刷新。
	vctx, vcancel := withTimeout(queryTimeout)
	defer vcancel()
	if vols, err := cli.VolumeList(vctx, client.VolumeListOptions{}); err == nil {
		out.Volumes = len(vols.Items)
	} else {
		logger.Warn(`查询 Docker 卷列表失败，概览卷数量将显示为 0`, zap.Error(err))
	}
}
