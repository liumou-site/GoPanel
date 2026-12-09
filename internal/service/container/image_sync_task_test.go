// image_sync_task_test.go 镜像同步的入参校验、端点路由与流式传输。
package container

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/image"
)

func TestNormalizeSyncImages(t *testing.T) {
	got, err := normalizeSyncImages([]string{` app:1 `, `app:1`, `nginx:1.27`})
	if err != nil || len(got) != 2 || strings.Compare(got[0], `app:1`) != 0 {
		t.Fatalf(`归一化失败: got=%v err=%v`, got, err)
	}
	for _, bad := range [][]string{nil, {`https://h/app:1`}} {
		if _, err := normalizeSyncImages(bad); err == nil {
			t.Fatalf(`应拒绝非法镜像列表 %v`, bad)
		}
	}
	if a := imageSyncResource(`a`, `b`, []string{`x`}); strings.Compare(a, imageSyncResource(`a`, `c`, []string{`x`})) == 0 {
		t.Fatal(`不同目标的防重入键不应相同`)
	}
}

// TestSyncImagesOptionsJSONBinding 前端提交 snake_case 请求体，字段必须绑定到
// 对应端点（历史上无 json tag 导致双端点皆空、回落同一默认引擎而误报
// 「源引擎与目标引擎不能相同」）。
func TestSyncImagesOptionsJSONBinding(t *testing.T) {
	body := `{"images":["postgres:19.0"],"from_endpoint":"unix:///run/kiri/docker.sock","to_endpoint":"unix:///var/run/docker.sock"}`
	var opts SyncImagesOptions
	if err := json.Unmarshal([]byte(body), &opts); err != nil {
		t.Fatalf(`请求体解析失败: %v`, err)
	}
	if strings.Compare(opts.FromEndpoint, `unix:///run/kiri/docker.sock`) != 0 {
		t.Fatalf(`源端点绑定错误: %q`, opts.FromEndpoint)
	}
	if strings.Compare(opts.ToEndpoint, `unix:///var/run/docker.sock`) != 0 {
		t.Fatalf(`目标端点绑定错误: %q`, opts.ToEndpoint)
	}
	if strings.Compare(opts.FromEndpoint, opts.ToEndpoint) == 0 {
		t.Fatal(`源与目标端点应不同`)
	}
	if len(opts.Images) != 1 || strings.Compare(opts.Images[0], `postgres:19.0`) != 0 {
		t.Fatalf(`镜像列表绑定错误: %v`, opts.Images)
	}
}

// TestSyncImageArchiveRoutes 源端导出、目标端导入，且请求落到各自端点。
func TestSyncImageArchiveRoutes(t *testing.T) {
	src := newFakeEngine(t)
	dst := newFakeEngineNoLeakCheck(t)
	const archive = `fake-tar-payload`
	src.handle(`GET`, `/images/get`, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(archive))
	})
	dst.handle(`POST`, `/images/load`, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || strings.Compare(string(body), archive) != 0 {
			t.Errorf(`目标端收到的归档不符: %q err=%v`, string(body), err)
		}
		_, _ = w.Write([]byte(`{"stream":"Loaded image: app:1\n"}`))
	})
	srcCli, err := NewClientAt(`unix://` + src.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srcCli.Close() }()
	dstCli, err := NewClientAt(`unix://` + dst.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dstCli.Close() }()

	progress := &testPullProgress{}
	if err := syncImageArchive(imageSyncArchiveParams{ctx: context.Background(), src: srcCli, dst: dstCli, refs: []string{`app:1`}, progress: progress}); err != nil {
		t.Fatalf(`同步失败: %v`, err)
	}
	foundGet, foundLoad := false, false
	for _, req := range src.recorded() {
		if strings.Compare(req.Method, http.MethodGet) == 0 && strings.HasPrefix(req.Path, `/images/get`) {
			foundGet = true
		}
	}
	for _, req := range dst.recorded() {
		if strings.Compare(req.Method, http.MethodPost) == 0 && strings.HasPrefix(req.Path, `/images/load`) {
			foundLoad = true
		}
	}
	if !foundGet || !foundLoad {
		t.Fatalf(`请求未落到对应端点: srcGet=%v dstLoad=%v`, foundGet, foundLoad)
	}
}

// TestSyncImageArchiveTargetFailure 目标端加载失败时错误原样带回，且不残留协程。
func TestSyncImageArchiveTargetFailure(t *testing.T) {
	src := newFakeEngine(t)
	dst := newFakeEngineNoLeakCheck(t)
	src.handle(`GET`, `/images/get`, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`fake-tar-payload`))
	})
	dst.handle(`POST`, `/images/load`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"load failed"}`))
	})
	srcCli, err := NewClientAt(`unix://` + src.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srcCli.Close() }()
	dstCli, err := NewClientAt(`unix://` + dst.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dstCli.Close() }()
	if err := syncImageArchive(imageSyncArchiveParams{ctx: context.Background(), src: srcCli, dst: dstCli, refs: []string{`app:1`}, progress: &testPullProgress{}}); err == nil {
		t.Fatal(`目标端加载失败应返回错误`)
	}
}

// syncLogProgress 记录同步过程的关键提示，用于断言跳过 / 覆盖分支。
type syncLogProgress struct {
	testPullProgress
	lines []string
}

func (p *syncLogProgress) Logf(format string, args ...any) {
	p.lines = append(p.lines, format)
}

// TestSyncCheckTarget 目标同 ID 跳过；同名 tag 不同 ID 提示覆盖。
func TestSyncCheckTarget(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/app:1/json`, http.StatusOK,
		image.InspectResponse{ID: `sha256:same`, RepoTags: []string{`app:1`}})
	cli, err := NewClientAt(`unix://` + f.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cli.Close() }()
	step := &imageSyncStep{image: `app:1`}
	progress := &syncLogProgress{}
	same, err := step.checkTarget(imageSyncCheckParams{ctx: context.Background(), cli: cli, refs: []string{`app:1`}, sourceID: `sha256:same`, progress: progress})
	if err != nil || !same {
		t.Fatalf(`同 ID 应跳过: same=%v err=%v`, same, err)
	}

	f.handleJSON(`GET`, `/images/app:1/json`, http.StatusOK,
		image.InspectResponse{ID: `sha256:other`, RepoTags: []string{`app:1`}})
	progress = &syncLogProgress{}
	same, err = step.checkTarget(imageSyncCheckParams{ctx: context.Background(), cli: cli, refs: []string{`app:1`}, sourceID: `sha256:same`, progress: progress})
	if err != nil || same {
		t.Fatalf(`不同 ID 不应跳过: same=%v err=%v`, same, err)
	}
	found := false
	for _, line := range progress.lines {
		if strings.Contains(line, `悬空`) {
			found = true
		}
	}
	if !found {
		t.Fatalf(`覆盖提示缺失: %v`, progress.lines)
	}
}
