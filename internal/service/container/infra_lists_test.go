// infra_lists_test.go 网络 / 卷 / 镜像详情列表与清理候选归集经伪引擎的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// TestListNetworksViaEngine 网络列表：字段映射与内置网络判定。
func TestListNetworksViaEngine(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{
		{Network: network.Network{ID: `n1`, Name: `bridge`, Driver: `bridge`, Scope: `local`, EnableIPv4: true}},
		{Network: network.Network{ID: `n2`, Name: `app-net`, Driver: `bridge`, Scope: `local`, EnableIPv4: true, EnableIPv6: true}},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{})
	s := &Service{}

	rows, err := s.ListNetworks()
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ListNetworks 不应报错: %v", err)
	}
	if rows == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if len(rows) != 2 {
		t.Fatalf("应返回 2 条网络，实际 %d", len(rows))
	}
	if strings.Compare(rows[0].ID, `n1`) != 0 || strings.Compare(rows[0].Name, `bridge`) != 0 || strings.Compare(rows[0].Driver, `bridge`) != 0 {
		t.Errorf("字段映射异常: %+v", rows[0])
	}
	if !rows[0].Builtin {
		t.Errorf("bridge 应为内置网络: %+v", rows[0])
	}
	if rows[1].Builtin {
		t.Errorf("自定义网络不应标记内置: %+v", rows[1])
	}
	if !rows[1].IPv6 {
		t.Errorf("IPv6 开关映射异常: %+v", rows[1])
	}

	// 引擎报错透传、数据为 nil
	f.handleJSON(`GET`, `/networks`, http.StatusInternalServerError,
		map[string]string{`message`: `network list failed`})
	res, err := s.ListNetworks()
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
}

// TestListVolumesViaEngine 卷列表：字段映射 + 用量（df）与引用（容器挂载）。
func TestListVolumesViaEngine(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes`, http.StatusOK, volume.ListResponse{
		Volumes: []volume.Volume{
			{Name: `data`, Driver: `local`, Mountpoint: `/var/lib/docker/volumes/data/_data`,
				CreatedAt: `2026-01-02T03:04:05Z`, Labels: map[string]string{`app`: `web`}},
			{Name: `cache`, Driver: `local`, Mountpoint: `/var/lib/docker/volumes/cache/_data`},
		},
	})
	f.handleJSON(`GET`, `/system/df`, http.StatusOK, systemDiskUsageWithVolume(2, 4096))
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `c1`, Names: []string{`/user-1`},
			Mounts: []container.MountPoint{{Type: `volume`, Name: `data`, Destination: `/data`}}},
	})
	s := &Service{}

	rows, err := s.ListVolumes()
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ListVolumes 不应报错: %v", err)
	}
	if rows == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if len(rows) != 2 {
		t.Fatalf("应返回 2 条卷，实际 %d", len(rows))
	}
	got := rows[0]
	if strings.Compare(got.Name, `data`) != 0 || strings.Compare(got.Driver, `local`) != 0 ||
		strings.Compare(got.Mountpoint, `/var/lib/docker/volumes/data/_data`) != 0 {
		t.Errorf("字段映射异常: %+v", got)
	}
	if got.SizeBytes != 4096 || got.RefCount != 2 {
		t.Errorf("用量映射异常: %+v", got)
	}
	if !got.InUse {
		t.Errorf("被容器挂载应标记使用中: %+v", got)
	}
	if !got.InUseKnown {
		t.Errorf("拿到容器挂载索引时使用状态应可判定: %+v", got)
	}
	if len(got.Labels) != 1 || strings.Compare(got.Labels[0], `app=web`) != 0 {
		t.Errorf("标签映射异常: %+v", got)
	}
	// 未统计到用量的卷：占用空间置 -1（引用数维持 0）
	if rows[1].SizeBytes != -1 || rows[1].RefCount != 0 {
		t.Errorf("未统计用量应为 size=-1 refCount=0: %+v", rows[1])
	}

	// 容器列表取不到时：有 system df 引用数的卷仍按引用数判定，
	// 两样都没有的卷状态必须是「未知」，不能冒充「未使用」
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `container list failed`})
	rows, err = s.ListVolumes()
	if err != nil {
		t.Fatalf("容器列表失败不应让卷列表整体报错: %v", err)
	}
	if !rows[0].InUseKnown || !rows[0].InUse {
		t.Errorf("退到 system df 引用数时应判为使用中: %+v", rows[0])
	}
	if rows[1].InUseKnown || rows[1].InUse {
		t.Errorf("两样统计都没有时应为「未知」而非未使用: %+v", rows[1])
	}
}

// TestImageDetailViaEngine 镜像详情：inspect → 视图字段映射。
func TestImageDetailViaEngine(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/nginx:1.27/json`, http.StatusOK, image.InspectResponse{
		ID:           `sha256:abc`,
		RepoTags:     []string{`nginx:1.27`},
		RepoDigests:  []string{`nginx@sha256:def`},
		Size:         1234,
		Created:      `2026-01-02T03:04:05Z`,
		Architecture: `amd64`,
		Os:           `linux`,
		Author:       `someone`,
	})
	s := &Service{}

	detail, err := s.ImageDetail(`nginx:1.27`)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ImageDetail 不应报错: %v", err)
	}
	if detail == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if strings.Compare(detail.ID, `sha256:abc`) != 0 || detail.SizeBytes != 1234 ||
		strings.Compare(detail.OS, `linux`) != 0 || strings.Compare(detail.Architecture, `amd64`) != 0 || strings.Compare(detail.Author, `someone`) != 0 {
		t.Errorf("字段映射异常: %+v", detail)
	}
	if len(detail.Tags) != 1 || strings.Compare(detail.Tags[0], `nginx:1.27`) != 0 {
		t.Errorf("标签映射异常: %+v", detail.Tags)
	}
}

// TestResolveCleanImages 清理候选归集：IDs 精确命中 + 补漏，Mode 查询，非法 Mode。
func TestResolveCleanImages(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/json`, http.StatusOK, []image.Summary{
		{ID: `sha256:aaaa`, RepoTags: nil, Size: 100, Created: 1},
		{ID: `sha256:bbbb`, RepoTags: nil, Size: 200, Created: 2},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{})
	s := &Service{}

	// IDs：命中候选的保留真实占用，未命中的补为空白条目
	items, err := s.resolveCleanImages(ImageCleanRequest{IDs: []string{`sha256:bbbb`, `sha256:zzzz`}})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("resolveCleanImages 不应报错: %v", err)
	}
	if items == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if len(items) != 2 {
		t.Fatalf("应归集 2 条，实际 %+v", items)
	}
	if strings.Compare(items[0].ID, `sha256:bbbb`) != 0 || items[0].SizeBytes != 200 {
		t.Errorf("命中候选应保留占用信息: %+v", items[0])
	}
	if strings.Compare(items[1].ID, `sha256:zzzz`) != 0 {
		t.Errorf("未命中候选应补白条目: %+v", items[1])
	}

	// Mode 查询
	items, err = s.resolveCleanImages(ImageCleanRequest{Mode: ImageCleanUntagged})
	if err != nil || len(items) != 2 {
		t.Errorf("Mode 查询异常: %v %+v", err, items)
	}

	// 非法 Mode
	res, err := s.resolveCleanImages(ImageCleanRequest{Mode: `bogus`})
	if err == nil {
		t.Fatal("非法 Mode 应报错")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
}

// TestListImagesAtTargetsExplicitEngine 显式目标引擎必须绕过默认 DOCKER_HOST，
// 直接读取目标 socket 的镜像列表（创建/上传选择普通用户引擎的基础）。
func TestListImagesAtTargetsExplicitEngine(t *testing.T) {
	newFakeEngine(t) // 默认引擎（镜像列表为空）
	f2 := newFakeEngineNoLeakCheck(t)
	f2.handleJSON(`GET`, `/images/json`, http.StatusOK, []image.Summary{
		{ID: `sha256:user-image`, RepoTags: []string{`local/user-image:latest`}},
	})
	endpoint := `unix://` + f2.sock

	old := availableEnginesFn
	defer func() { availableEnginesFn = old }()
	availableEnginesFn = func(string) []settingsdata.EngineCandidate {
		return []settingsdata.EngineCandidate{{
			Kind: settingsdata.KindPodman, Endpoint: endpoint, Owner: `testuser`,
			Exists: true, Accessible: true,
		}}
	}

	rows, err := (&Service{}).ListImagesAt(endpoint, ``, ``)
	if err != nil {
		t.Fatalf(`ListImagesAt 不应报错：%v`, err)
	}
	if len(rows) != 1 || len(rows[0].Tags) == 0 || strings.Compare(rows[0].Tags[0], `local/user-image:latest`) != 0 {
		t.Fatalf(`应读取目标引擎镜像，实际 %+v`, rows)
	}
}
