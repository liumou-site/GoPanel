package nerdctlapi

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

func TestContainerPauseUnpauseUpdate(t *testing.T) {
	dir := fakeNerdctl(t)
	argsFile := filepath.Join(dir, "args.log")
	t.Setenv(`FAKE_NERDCTL_ARGS`, argsFile)
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()

	for _, action := range []string{`pause`, `unpause`} {
		resp, err := http.Post(srv.URL+`/containers/c1/`+action, `application/json`, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf(`%s 返回 %d`, action, resp.StatusCode)
		}
	}
	body := `{"NanoCpus":1500000000,"Memory":1073741824,"MemorySwap":2147483648,"RestartPolicy":{"Name":"on-failure","MaximumRetryCount":3}}`
	resp, err := http.Post(srv.URL+`/containers/c1/update`, `application/json`, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf(`update 返回 %d: %s`, resp.StatusCode, raw)
	}
	logged, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(logged)
	for _, want := range []string{`--cpus 1.5`, `--memory 1073741824`, `--memory-swap 2147483648`, `--restart on-failure:3`, `c1`} {
		if !strings.Contains(text, want) {
			t.Fatalf(`update 参数缺少 %q: %s`, want, text)
		}
	}
}

func TestContainerArchiveGetHeadAndPut(t *testing.T) {
	dir := fakeNerdctl(t)
	t.Setenv(`FAKE_NERDCTL_ARGS`, filepath.Join(dir, "args.log"))
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()

	resp, err := http.Get(srv.URL + `/containers/c1/archive?path=/etc/hostname`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf(`archive GET 返回 %d: %s`, resp.StatusCode, raw)
	}
	if strings.Compare(resp.Header.Get(`Content-Type`), `application/x-tar`) != 0 {
		t.Fatalf(`archive GET Content-Type 异常: %s`, resp.Header.Get(`Content-Type`))
	}
	tr := tar.NewReader(resp.Body)
	header, err := tr.Next()
	if err != nil {
		t.Fatalf(`读取 archive tar 失败: %v`, err)
	}
	if strings.Compare(header.Name, `hostname`) != 0 {
		t.Fatalf(`archive tar 顶层名称异常: %q`, header.Name)
	}
	content, _ := io.ReadAll(tr)
	if strings.Compare(strings.TrimSpace(string(content)), `hello`) != 0 {
		t.Fatalf(`archive tar 内容异常: %q`, string(content))
	}

	head, err := http.Head(srv.URL + `/containers/c1/archive?path=/etc/hostname`)
	if err != nil {
		t.Fatal(err)
	}
	_ = head.Body.Close()
	if head.StatusCode != http.StatusOK {
		t.Fatalf(`archive HEAD 返回 %d`, head.StatusCode)
	}
	encodedStat := head.Header.Get(archivePathStatHeader)
	if strings.Compare(encodedStat, ``) == 0 {
		t.Fatalf(`archive HEAD 缺少 %s`, archivePathStatHeader)
	}
	var stat container.PathStat
	decoded, err := base64.StdEncoding.DecodeString(encodedStat)
	if err != nil {
		t.Fatalf(`stat 头不是 base64: %v`, err)
	}
	if err := json.Unmarshal(decoded, &stat); err != nil {
		t.Fatalf(`stat 头不是 JSON: %v`, err)
	}
	if stat.Mode.IsDir() || stat.Size != int64(len("hello\n")) {
		t.Fatalf(`stat 头异常: %+v`, stat)
	}

	var body bytes.Buffer
	tw := tar.NewWriter(&body)
	_ = tw.WriteHeader(&tar.Header{Name: `a.txt`, Mode: 0o644, Size: 2})
	_, _ = tw.Write([]byte(`hi`))
	_ = tw.Close()
	req, err := http.NewRequest(http.MethodPut, srv.URL+`/containers/c1/archive?path=/tmp`, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(`Content-Type`, `application/x-tar`)
	respPut, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = respPut.Body.Close() }()
	if respPut.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(respPut.Body)
		t.Fatalf(`archive PUT 返回 %d: %s`, respPut.StatusCode, raw)
	}
	logged, err := os.ReadFile(filepath.Join(dir, "args.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logged), `a.txt`) || !strings.Contains(string(logged), `c1:/tmp/`) {
		t.Fatalf(`archive PUT 未调用 nerdctl cp 或目标路径异常: %s`, logged)
	}
}

func TestContainerEventsTranslation(t *testing.T) {
	fakeNerdctl(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/events?since=2026-12-14T05:00:00Z`, nil)
	handle(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(`events 返回 %d: %s`, rec.Code, rec.Body.String())
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf(`events 应过滤 moby 且保留 2 条，实际 %d: %s`, len(lines), rec.Body.String())
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf(`events 首行不是 JSON: %v`, err)
	}
	if first[`Action`] != `start` || first[`id`] != `c1` {
		t.Fatalf(`events start 翻译异常: %+v`, first)
	}
	var second map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf(`events 次行不是 JSON: %v`, err)
	}
	if second[`Action`] != `die` {
		t.Fatalf(`events die 翻译异常: %+v`, second)
	}
	actor, _ := second[`Actor`].(map[string]any)
	attrs, _ := actor[`Attributes`].(map[string]any)
	if attrs[`exitCode`] != `3` {
		t.Fatalf(`events exitCode 翻译异常: %+v`, second)
	}
}

func TestImageGetAndBuild(t *testing.T) {
	dir := fakeNerdctl(t)
	t.Setenv(`FAKE_NERDCTL_ARGS`, filepath.Join(dir, "args.log"))
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()

	resp, err := http.Get(srv.URL + `/images/get?names=nginx:latest&names=busybox:latest`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || strings.Compare(strings.TrimSpace(string(raw)), `TARBALL`) != 0 {
		t.Fatalf(`images/get 返回 %d: %q`, resp.StatusCode, raw)
	}
	if strings.Compare(resp.Header.Get(`Content-Type`), `application/x-tar`) != 0 {
		t.Fatalf(`images/get Content-Type 异常: %s`, resp.Header.Get(`Content-Type`))
	}

	var body bytes.Buffer
	tw := tar.NewWriter(&body)
	_ = tw.WriteHeader(&tar.Header{Name: `Dockerfile`, Mode: 0o644, Size: int64(len("FROM busybox\n"))})
	_, _ = tw.Write([]byte("FROM busybox\n"))
	_ = tw.WriteHeader(&tar.Header{Name: `a.txt`, Mode: 0o644, Size: 2})
	_, _ = tw.Write([]byte(`hi`))
	_ = tw.Close()
	req, err := http.NewRequest(http.MethodPost, srv.URL+`/build?t=app:1&t=app:2&dockerfile=Dockerfile&buildargs=%7B%22A%22%3A%22B%22%7D&labels=%7B%22l%22%3A%22v%22%7D&nocache=1&pull=1&rm=0`, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(`Content-Type`, `application/x-tar`)
	respBuild, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = respBuild.Body.Close() }()
	if respBuild.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(respBuild.Body)
		t.Fatalf(`build 返回 %d: %s`, respBuild.StatusCode, raw)
	}
	buildBody, _ := io.ReadAll(respBuild.Body)
	var messages []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(buildBody)), "\n") {
		var msg map[string]string
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf(`build 输出不是 JSON 行: %s`, line)
		}
		messages = append(messages, msg)
	}
	if len(messages) != 2 || !strings.Contains(messages[0][`stream`], `step 1`) {
		t.Fatalf(`build 流式输出异常: %+v`, messages)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`--progress plain`, `--file Dockerfile`, `--tag app:1`, `--tag app:2`, `--build-arg A=B`, `--label l=v`, `--no-cache`, `--pull`, `--rm=false`} {
		if !strings.Contains(string(args), want) {
			t.Fatalf(`build 参数缺少 %q: %s`, want, args)
		}
	}
}

func TestDistributionInspectAgainstRegistry(t *testing.T) {
	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc(`/token`, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"token":"testtoken"}`)
	})
	mux.HandleFunc(`/v2/demo/manifests/latest`, func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.Header.Get(`Authorization`), `Bearer testtoken`) != 0 {
			w.Header().Set(`WWW-Authenticate`, `Bearer realm="`+serverURL+`/token",service="test",scope="repository:demo:pull"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set(`Content-Type`, `application/vnd.oci.image.index.v1+json`)
		w.Header().Set(`Docker-Content-Digest`, `sha256:1111111111111111111111111111111111111111111111111111111111111111`)
		_, _ = io.WriteString(w, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":"sha256:2222","platform":{"architecture":"amd64","os":"linux"}}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	serverURL = srv.URL
	oldClient := distributionHTTPClient
	distributionHTTPClient = srv.Client()
	defer func() { distributionHTTPClient = oldClient }()

	host := strings.TrimPrefix(srv.URL, `http://`)
	inspect, err := distributionInspect(context.Background(), host+`/demo:latest`, ``, distributionHTTPClient)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(inspect.Descriptor.MediaType, `application/vnd.oci.image.index.v1+json`) != 0 {
		t.Fatalf(`distribution mediaType 异常: %+v`, inspect.Descriptor)
	}
	if strings.Compare(inspect.Descriptor.Digest.String(), `sha256:1111111111111111111111111111111111111111111111111111111111111111`) != 0 {
		t.Fatalf(`distribution digest 异常: %s`, inspect.Descriptor.Digest)
	}
	if len(inspect.Platforms) != 1 || strings.Compare(inspect.Platforms[0].Architecture, `amd64`) != 0 {
		t.Fatalf(`distribution platforms 异常: %+v`, inspect.Platforms)
	}
}

func TestBuildAvailableProbe(t *testing.T) {
	dir := fakeNerdctl(t)
	if err := os.WriteFile(filepath.Join(dir, `buildctl`), []byte("#!/bin/sh\necho Worker\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := BuildAvailable(); err != nil {
		t.Fatalf(`buildctl 可用时探测失败: %v`, err)
	}
	t.Setenv(`PATH`, t.TempDir())
	if err := BuildAvailable(); err == nil {
		t.Fatalf(`缺少 buildctl 时应探测失败`)
	}
}
