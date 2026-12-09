// system_info_test.go 概览采集（collectSystemInfo / Counts）经伪引擎的单测。
package container

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/build"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/api/types/volume"
)

// waitInfoIdle 等待概览的异步磁盘补齐收尾（flush 会清 collecting 标记）。
//
// Info() 冷路径把慢速磁盘扫描丢到后台就返回，测试若立即结束，这个 goroutine
// 会拖尾到 goleak 检查 —— 而且此时 t.Setenv 已还原 DOCKER_HOST，goroutine
// 一旦重新解析端点就可能连上宿主机真实引擎（不该在单测里发生）。
// 先等它跑完再让清理流程走。
func waitInfoIdle(t *testing.T, s *Service) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.info.mu.Lock()
		busy := s.info.collecting
		s.info.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(`概览异步采集 2s 内未结束`)
}

// mountSystemInfo 挂载概览采集所需的全部端点，返回后可按需覆写。
func mountSystemInfo(f *fakeEngine) {
	f.handleJSON(`GET`, `/version`, http.StatusOK, system.VersionResponse{
		Version: `27.5.1`, APIVersion: fakeAPIVersion, Os: `linux`, Arch: `amd64`,
	})
	f.handleJSON(`GET`, `/info`, http.StatusOK, system.Info{
		Name: `dev-host`, OSType: `linux`, Architecture: `amd64`,
		Containers: 5, ContainersRunning: 3, ContainersPaused: 1, ContainersStopped: 1,
		Images: 7, CgroupDriver: `systemd`, DockerRootDir: `/var/lib/docker`, Driver: `overlay2`,
	})
	f.handleJSON(`GET`, `/system/df`, http.StatusOK, system.DiskUsage{
		ImageUsage:      &image.DiskUsage{TotalSize: 1024, TotalCount: 7},
		ContainerUsage:  &container.DiskUsage{TotalSize: 2048, TotalCount: 5},
		VolumeUsage:     &volume.DiskUsage{TotalSize: 4096, TotalCount: 2},
		BuildCacheUsage: &build.DiskUsage{TotalSize: 512, TotalCount: 1},
	})
	f.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{{Name: `bridge`}, {Name: `none`}})
}

// TestCollectSystemInfo 字段映射：版本 / Info 计数 / 磁盘占用 / 网络数。
func TestCollectSystemInfo(t *testing.T) {
	f := newFakeEngine(t)
	mountSystemInfo(f)
	s := &Service{}

	info, err := s.collectSystemInfo(nil)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("collectSystemInfo 不应报错: %v", err)
	}
	if info == nil {
		t.Fatal("collectSystemInfo 成功时不应返回 nil 数据")
	}
	if strings.Compare(info.Version, `27.5.1`) != 0 || strings.Compare(info.APIVersion, fakeAPIVersion) != 0 {
		t.Errorf("版本映射 = %s/%s", info.Version, info.APIVersion)
	}
	if strings.Compare(info.OS, `linux`) != 0 || strings.Compare(info.Arch, `amd64`) != 0 {
		t.Errorf("系统信息映射 = %s/%s", info.OS, info.Arch)
	}
	if info.ContainersTotal != 5 || info.ContainersRunning != 3 ||
		info.ContainersPaused != 1 || info.ContainersStopped != 1 {
		t.Errorf("容器计数映射异常: %+v", info)
	}
	if info.Images != 7 || info.Networks != 2 {
		t.Errorf("镜像/网络数 = %d/%d", info.Images, info.Networks)
	}
	if strings.Compare(info.CgroupDriver, `systemd`) != 0 || strings.Compare(info.DockerRootDir, `/var/lib/docker`) != 0 ||
		strings.Compare(info.StorageDriver, `overlay2`) != 0 {
		t.Errorf("引擎配置映射异常: %+v", info)
	}
	if info.ImagesSize != 1024 || info.ContainersSize != 2048 ||
		info.VolumesSize != 4096 || info.Volumes != 2 || info.BuildCacheSize != 512 {
		t.Errorf("磁盘占用映射异常: %+v", info)
	}

	// static 非空时复用缓存版本，不再请求 /version
	before := 0
	for _, r := range f.recorded() {
		if strings.Compare(r.Path, `/version`) == 0 {
			before++
		}
	}
	cached, err := s.collectSystemInfo(&SystemInfo{Version: `1.2.3`, APIVersion: `1.40`})
	if err != nil || cached == nil {
		t.Fatalf("带 static 采集失败: %v", err)
	}
	if strings.Compare(cached.Version, `1.2.3`) != 0 || strings.Compare(cached.APIVersion, `1.40`) != 0 {
		t.Errorf("应复用 static 版本，实际 %s/%s", cached.Version, cached.APIVersion)
	}
	after := 0
	for _, r := range f.recorded() {
		if strings.Compare(r.Path, `/version`) == 0 {
			after++
		}
	}
	if after != before {
		t.Errorf("带 static 不应再请求 /version，请求数 %d → %d", before, after)
	}
}

// TestCollectSystemInfoDiskUsageFallback 磁盘扫描失败回退 VolumeList 数卷，占用置 0。
func TestCollectSystemInfoDiskUsageFallback(t *testing.T) {
	f := newFakeEngine(t)
	mountSystemInfo(f)
	f.handleJSON(`GET`, `/system/df`, http.StatusInternalServerError,
		map[string]string{`message`: `df timeout`})
	f.handleJSON(`GET`, `/volumes`, http.StatusOK, volume.ListResponse{
		Volumes: []volume.Volume{{Name: `v1`}, {Name: `v2`}, {Name: `v3`}},
	})
	s := &Service{}

	info, err := s.collectSystemInfo(nil)
	if err != nil {
		t.Fatalf("磁盘扫描失败不应整体报错: %v", err)
	}
	if info == nil {
		t.Fatal("失败回退后仍应返回数据")
	}
	if info.Volumes != 3 {
		t.Errorf("卷数应来自 VolumeList 兜底，实际 %d", info.Volumes)
	}
	if info.ImagesSize != 0 || info.ContainersSize != 0 || info.VolumesSize != 0 {
		t.Errorf("磁盘占用不可用时应为 0，实际 %+v", info)
	}
	if info.ContainersTotal != 5 {
		t.Errorf("其它字段不受影响，ContainersTotal = %d", info.ContainersTotal)
	}
}

// TestCounts 从概览读取资源计数（首页统计用）。
func TestCounts(t *testing.T) {
	f := newFakeEngine(t)
	mountSystemInfo(f)
	s := &Service{}

	counts, err := s.Counts()
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("Counts 不应报错: %v", err)
	}
	if counts == nil {
		t.Fatal("Counts 成功时不应返回 nil 数据")
	}
	if counts.Containers != 5 || counts.ContainersRunning != 3 || counts.Images != 7 {
		t.Errorf("Counts = %+v，期望 5/3/7", counts)
	}
	waitInfoIdle(t, s)
}
