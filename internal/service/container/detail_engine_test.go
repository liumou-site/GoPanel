// detail_engine_test.go 容器 / 卷详情经伪引擎的单测（build* 转换本身另有纯函数单测）。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/api/types/volume"
)

// systemDiskUsageWithVolume 构造带卷用量明细的 system df 响应（Verbose 口径）。
func systemDiskUsageWithVolume(refCount, size int64) system.DiskUsage {
	return system.DiskUsage{
		VolumeUsage: &volume.DiskUsage{
			Items: []volume.Volume{{
				Name:      `data`,
				UsageData: &volume.UsageData{RefCount: refCount, Size: size},
			}},
		},
	}
}

// TestContainerDetailViaEngine 容器详情：inspect → 视图字段映射。
func TestContainerDetailViaEngine(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/web-demo/json`, http.StatusOK, sampleInspect(t))
	s := &Service{}

	detail, err := s.ContainerDetail(`web-demo`)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ContainerDetail 不应报错: %v", err)
	}
	if detail == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if strings.Compare(detail.Name, `web-demo`) != 0 || strings.Compare(detail.Image, `nginx:1.27`) != 0 {
		t.Errorf("字段映射异常: %+v", detail)
	}
}

// TestContainerDetailEngineError 引擎查询失败时错误透传。
func TestContainerDetailEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/gone/json`, http.StatusNotFound,
		map[string]string{`message`: `No such container: gone`})
	s := &Service{}

	detail, err := s.ContainerDetail(`gone`)
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if detail != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", detail)
	}
}

// TestVolumeDetailViaEngine 卷详情：inspect + system df 用量 + 引用容器清单。
func TestVolumeDetailViaEngine(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes/data`, http.StatusOK, volume.Volume{
		Name: `data`, Driver: `local`, Scope: `local`,
		Mountpoint: `/var/lib/docker/volumes/data/_data`,
		CreatedAt:  `2026-01-02T03:04:05Z`,
		Labels:     map[string]string{`app`: `web`},
	})
	f.handleJSON(`GET`, `/system/df`, http.StatusOK, systemDiskUsageWithVolume(3, 4096))
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `c1`, Names: []string{`/user-1`},
			Mounts: []container.MountPoint{{Type: `volume`, Name: `data`, Destination: `/var/lib/data`}}},
	})
	s := &Service{}

	detail, err := s.VolumeDetail(`data`)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("VolumeDetail 不应报错: %v", err)
	}
	if detail == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if strings.Compare(detail.Name, `data`) != 0 || strings.Compare(detail.Driver, `local`) != 0 || strings.Compare(detail.Mountpoint, `/var/lib/docker/volumes/data/_data`) != 0 {
		t.Errorf("字段映射异常: %+v", detail)
	}
	if detail.Size != 4096 || detail.RefCount != 3 {
		t.Errorf("用量映射异常: size=%d refCount=%d", detail.Size, detail.RefCount)
	}
	if len(detail.Containers) != 1 || strings.Compare(detail.Containers[0].Name, `user-1`) != 0 {
		t.Errorf("引用容器异常: %+v", detail.Containers)
	}
}

// TestVolumeDetailUsageUnavailable 用量统计失败不阻断详情（用量字段停在 -1）。
func TestVolumeDetailUsageUnavailable(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes/data`, http.StatusOK,
		volume.Volume{Name: `data`, Driver: `local`})
	f.handleJSON(`GET`, `/system/df`, http.StatusInternalServerError,
		map[string]string{`message`: `df failed`})
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `list failed`})
	s := &Service{}

	detail, err := s.VolumeDetail(`data`)
	if err != nil {
		t.Fatalf("用量失败不应整体报错: %v", err)
	}
	if detail == nil {
		t.Fatal("失败回退后仍应返回数据")
	}
	if strings.Compare(detail.Name, `data`) != 0 {
		t.Errorf("基础字段应照常返回: %+v", detail)
	}
	if detail.RefCount != -1 || detail.Size != -1 {
		t.Errorf("用量不可用时应为 -1，实际 refCount=%d size=%d", detail.RefCount, detail.Size)
	}
	if detail.Containers == nil {
		t.Error("容器清单应归一为空切片（非 nil）")
	}
}
