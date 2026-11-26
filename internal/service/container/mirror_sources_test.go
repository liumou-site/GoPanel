// mirror_sources_test.go 镜像加速源解析的单元测试。
package container

import (
	"strings"
	"testing"
)

// TestParseMirrorSourcesPayload 解析加速源 API 的真实结构（旧的 value 数组 + Count 包装）。
func TestParseMirrorSourcesPayload(t *testing.T) {
	body := []byte(`{
  "value": [
    {
      "name": "毫秒镜像（免费版）",
      "url": "https://docker.1ms.run",
      "tags": [{"name": "CloudFlare", "color": "#F6821E"}],
      "access": "public",
      "selectable": true,
      "official": false,
      "status": "online",
      "lastCheck": "2026-10-17 12:24:12"
    },
    {
      "name": "Docker Hub",
      "url": "https://registry-1.docker.io",
      "tags": [{"name": "官方", "color": "#00BFFF"}],
      "access": "public",
      "selectable": false,
      "official": true,
      "status": "online",
      "lastCheck": "2026-10-17 12:24:12"
    }
  ],
  "Count": 2
}`)
	items, err := parseMirrorSourcesPayload(body)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("应解析出 2 个加速源，实际 %d", len(items))
	}
	first := items[0]
	if first.Name != `毫秒镜像（免费版）` || first.URL != `https://docker.1ms.run` {
		t.Errorf("名称/地址解析错误：%s %s", first.Name, first.URL)
	}
	if !first.Selectable || first.Official || first.Status != `online` || first.Access != `public` {
		t.Errorf("可选性/官方/状态/访问方式解析错误：%+v", first)
	}
	if len(first.Tags) != 1 || first.Tags[0].Name != `CloudFlare` || first.Tags[0].Color != `#F6821E` {
		t.Errorf("标签解析错误：%+v", first.Tags)
	}
	if first.LastCheck != `2026-10-17 12:24:12` {
		t.Errorf("最近检测时间映射错误（应为 last_check）: %q", first.LastCheck)
	}
	if items[1].Official != true || items[1].Selectable {
		t.Errorf("官方源应标记 official 且不可选：%+v", items[1])
	}
}

// TestAutoMirrorSiteFrom 面板加速未配置时的兜底站点挑选：跳过官方 / 需登录 /
// 离线 / 不可选源，取首个可匿名查询的加速站点，地址压成主机[:端口]。
func TestAutoMirrorSiteFrom(t *testing.T) {
	items := []MirrorSource{
		{Name: "官方", URL: "https://registry-1.docker.io", Status: "online", Official: true, Access: "public"},
		{Name: "需登录", URL: "https://login.example.com", Status: "online", Selectable: true, Access: "login"},
		{Name: "已离线", URL: "https://offline.example.com", Status: "offline", Selectable: true, Access: "public"},
		{Name: "不可选", URL: "https://locked.example.com", Status: "online", Selectable: false, Access: "public"},
		{Name: "可用", URL: "https://docker.1ms.run/", Status: "online", Selectable: true, Access: "public"},
		{Name: "备用", URL: "https://docker.1panel.live", Status: "online", Selectable: true, Access: "public"},
	}
	if got := autoMirrorSitesFrom(items, 1); len(got) != 1 || got[0] != `docker.1ms.run` {
		t.Fatalf("应取首个公开可选源的主机段，实际 %v", got)
	}
	if got := autoMirrorSitesFrom(nil, 1); len(got) != 0 {
		t.Fatalf("无可用源应返回空，实际 %v", got)
	}
	if got := autoMirrorSitesFrom(items[:4], 1); len(got) != 0 {
		t.Fatalf("只有官方 / 需登录 / 离线源时应返回空，实际 %v", got)
	}
}

// TestAutoMirrorSitesFrom 多候选挑选：按加速源顺序取前 max 个公开可选源，
// 官方 / 需登录 / 离线源全部跳过（Docker Hub tag 查询会依次尝试这些站点）。
func TestAutoMirrorSitesFrom(t *testing.T) {
	items := []MirrorSource{
		{Name: "官方", URL: "https://registry-1.docker.io", Status: "online", Official: true, Access: "public"},
		{Name: "需登录", URL: "https://login.example.com", Status: "online", Selectable: true, Access: "login"},
		{Name: "已离线", URL: "https://offline.example.com", Status: "offline", Selectable: true, Access: "public"},
		{Name: "可用", URL: "https://docker.1ms.run/", Status: "online", Selectable: true, Access: "public"},
		{Name: "备用", URL: "https://docker.1panel.live", Status: "online", Selectable: true, Access: "public"},
		{Name: "第三", URL: "https://dockerproxy.net", Status: "online", Selectable: true, Access: "public"},
	}
	got := autoMirrorSitesFrom(items, 3)
	want := []string{`docker.1ms.run`, `docker.1panel.live`, `dockerproxy.net`}
	if len(got) != len(want) {
		t.Fatalf("应取 3 个候选站点，实际 %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("候选站点顺序不符：%v，期望 %v", got, want)
		}
	}
	// max 限制生效
	if got := autoMirrorSitesFrom(items, 1); len(got) != 1 || got[0] != `docker.1ms.run` {
		t.Fatalf("max=1 应只返回首个站点，实际 %v", got)
	}
	// 无可用源 / max 非正数：空结果
	if got := autoMirrorSitesFrom(items[:3], 3); len(got) != 0 {
		t.Fatalf("只有官方 / 需登录 / 离线源时应返回空，实际 %v", got)
	}
	if got := autoMirrorSitesFrom(items, 0); len(got) != 0 {
		t.Fatalf("max=0 应返回空，实际 %v", got)
	}
}

// TestOnlineMirrorSources 过滤：只保留 status=online，与 selectable/official/access 无关。
func TestOnlineMirrorSources(t *testing.T) {
	input := []MirrorSource{
		{Name: "在线可用", URL: "https://a.run", Status: "online", Selectable: true},
		{Name: "离线源", URL: "https://b.run", Status: "offline", Selectable: true},
		{Name: "官方在线", URL: "https://hub.io", Status: "online", Official: true, Selectable: false},
		{Name: "未填状态", URL: "https://c.run", Status: ""},
		{Name: "大小写差异", URL: "https://d.run", Status: "Online"},
		{Name: "首尾空格", URL: "https://e.run", Status: "  online  "},
	}
	out := onlineMirrorSources(input)
	if len(out) != 4 {
		t.Fatalf("应保留 4 个在线源（含大小写/空格变体），实际 %d: %+v", len(out), out)
	}
	wantURLs := map[string]bool{
		"https://a.run": true, "https://hub.io": true,
		"https://d.run": true, "https://e.run": true,
	}
	for _, it := range out {
		if !wantURLs[it.URL] {
			t.Errorf("过滤后出现不应保留的源：%+v", it)
		}
		delete(wantURLs, it.URL)
	}
	if len(wantURLs) != 0 {
		t.Errorf("过滤后缺失预期在线源：%+v", wantURLs)
	}
	// 空输入返回空切片（不返回 nil 之外的异常）
	if got := onlineMirrorSources(nil); len(got) != 0 {
		t.Errorf("空输入应返回空切片，实际 %+v", got)
	}
}

// TestParseMirrorSourcesPayloadEmpty value 为空数组时报错。
func TestParseMirrorSourcesPayloadEmpty(t *testing.T) {
	_, err := parseMirrorSourcesPayload([]byte(`{"value": [], "Count": 0}`))
	if err == nil || !strings.Contains(err.Error(), `为空`) {
		t.Fatalf("空响应应报错，实际 %v", err)
	}
}

// TestParseMirrorSourcesPayloadMalformed 非法 JSON 时报错。
func TestParseMirrorSourcesPayloadMalformed(t *testing.T) {
	_, err := parseMirrorSourcesPayload([]byte(`not-json`))
	if err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}

// TestParseMirrorSourcesPayloadArray 上游当前形态：顶层直接返回数组。
func TestParseMirrorSourcesPayloadArray(t *testing.T) {
	body := []byte(`[
  {
    "name": "毫秒镜像（免费版）",
    "url": "https://docker.1ms.run",
    "tags": [{"name": "CloudFlare", "color": "#F6821E"}],
    "access": "public",
    "selectable": true,
    "official": false,
    "status": "online",
    "lastCheck": "2026-10-28 21:24:36"
  },
  {
    "name": "Docker Hub",
    "url": "https://registry-1.docker.io",
    "tags": [{"name": "官方", "color": "#00BFFF"}],
    "access": "public",
    "selectable": false,
    "official": true,
    "status": "online",
    "lastCheck": "2026-10-28 21:24:36"
  }
]`)
	items, err := parseMirrorSourcesPayload(body)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("应解析出 2 个加速源，实际 %d", len(items))
	}
	if items[0].URL != `https://docker.1ms.run` || items[1].Official != true {
		t.Errorf("数组结构解析错误：%+v", items)
	}
}

// TestParseMirrorSourcesPayloadArrayWithWhitespace 数组前有空白/BOM 仍可解析。
func TestParseMirrorSourcesPayloadArrayWithWhitespace(t *testing.T) {
	body := []byte("\n\t[{\"name\":\"x\",\"url\":\"https://a.b\"}]\n")
	items, err := parseMirrorSourcesPayload(body)
	if err != nil || len(items) != 1 || items[0].URL != `https://a.b` {
		t.Fatalf("带空白的数组应解析成功，实际 items=%+v err=%v", items, err)
	}
}

// TestParseMirrorSourcesPayloadArrayEmpty 顶层空数组时报错。
func TestParseMirrorSourcesPayloadArrayEmpty(t *testing.T) {
	_, err := parseMirrorSourcesPayload([]byte(`[]`))
	if err == nil || !strings.Contains(err.Error(), `为空`) {
		t.Fatalf("空数组应报错，实际 %v", err)
	}
}

// TestParseMirrorSourcesPayloadEmptyBody 空响应体时报错。
func TestParseMirrorSourcesPayloadEmptyBody(t *testing.T) {
	_, err := parseMirrorSourcesPayload([]byte("  "))
	if err == nil || !strings.Contains(err.Error(), `为空`) {
		t.Fatalf("空响应体应报错，实际 %v", err)
	}
}

// TestClipRaw 原始响应截断：短文本原样保留，长文本保留头尾并标注截断。
func TestClipRaw(t *testing.T) {
	short := "  [{\"name\":\"x\"}]  "
	if got := clipRaw(short); got != `[{"name":"x"}]` {
		t.Fatalf("短响应应仅去空白，实际 %q", got)
	}
	long := "HEAD" + strings.Repeat("x", mirrorSourcesRawLimit) + "TAIL"
	got := clipRaw(long)
	if !strings.HasPrefix(got, "HEAD") || !strings.HasSuffix(got, "TAIL") {
		t.Fatalf("截断后应保留头尾，实际前 20 字符 %q、后 20 字符 %q", got[:20], got[len(got)-20:])
	}
	if !strings.Contains(got, `已截断`) {
		t.Fatal("截断后应标注已截断")
	}
}
