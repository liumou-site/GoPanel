// store_live_gofix_test.go 真实制品库验证（临时文件，验证后删除）：
// 以 docker.cnb.cool/liumou_site/gofix/gofix 为目标，验证 Docker 应用版本
// 检查「仅镜像标签」链路：CNB OpenAPI、标准 Registry v2、安装版本列表接口。
// 需要环境变量 GOPANEL_LIVE_CNB_TOKEN（CNB 访问令牌）才会执行，否则跳过。
package service

import (
	"net/http"
	"os"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// gofixSpecTOML 与商店 apps/gofix.toml 同构的最小描述（镜像走 ${CHANNEL_IMAGE}）
const gofixSpecTOML = `
schema  = "gopanel.store/v1"
ident   = "gofix"
name    = "GoFix"
version = "0.1.12"
type    = "docker"
compose = """
services:
  gofix:
    image: ${CHANNEL_IMAGE}
"""
[[channels]]
name  = "stable"
label = "稳定版"
image = "docker.cnb.cool/liumou_site/gofix/gofix:0.1.12"
default = true
`

func liveCNBToken(t *testing.T) string {
	t.Helper()
	token := strings.TrimSpace(os.Getenv(`GOPANEL_LIVE_CNB_TOKEN`))
	if token == `` {
		t.Skip(`未配置 GOPANEL_LIVE_CNB_TOKEN，跳过真实制品库验证`)
	}
	// 真实请求会在进程内留下 HTTP/2 空闲连接（后台 read-loop goroutine），
	// 测试结束时主动关闭，避免包内 goleak 检查误报泄漏
	t.Cleanup(func() { http.DefaultClient.CloseIdleConnections() })
	return token
}

// TestLiveGofixRegistryTagsOpenAPI CNB OpenAPI 链路：制品名按「镜像路径去命名空间」
// 解析为 gofix/gofix，能取到实际镜像 tag（latest / 0.1.12）。
func TestLiveGofixRegistryTagsOpenAPI(t *testing.T) {
	t.Setenv(`GOPANEL_CNB_TOKEN`, liveCNBToken(t))
	spec, err := ParseStoreApp([]byte(gofixSpecTOML))
	if err != nil {
		t.Fatalf("解析 gofix 描述失败: %v", err)
	}
	if !storeSpecHasCNBRegistryImage(spec) {
		t.Fatal("gofix 镜像应识别为 CNB 制品库托管")
	}
	pkg, ok := storeRegistryPackageOf(`liumou_site/gofix/gofix`, `liumou_site/GoFix`)
	if !ok || pkg.Name != `gofix/gofix` {
		t.Fatalf("制品名拆分不符: %+v (ok=%v)", pkg, ok)
	}
	result, err := storeAppRegistryTags(spec, `liumou_site/GoFix`)
	if err != nil {
		t.Fatalf("OpenAPI 拉取镜像 tag 失败: %v", err)
	}
	names := make([]string, 0, len(result.Tags))
	for _, tag := range result.Tags {
		names = append(names, tag.Name)
	}
	t.Logf("OpenAPI 镜像 tag: %v (source=%s platform=%s)", names, result.Source, result.Platform)
	if result.Source != storeTagSourceRegistry || result.Platform != `cnb` {
		t.Fatalf("来源标注不符: %+v", result)
	}
	if len(result.Tags) == 0 {
		t.Fatal("制品库中应存在可用镜像 tag")
	}
}

// TestLiveGofixImageV2Tags 标准 Registry v2 链路：匿名挑战换令牌（携带 CNB
// 访问令牌授权私有镜像），tags/list 返回实际镜像 tag。
func TestLiveGofixImageV2Tags(t *testing.T) {
	liveCNBToken(t)
	t.Setenv(`GOPANEL_CNB_TOKEN`, os.Getenv(`GOPANEL_LIVE_CNB_TOKEN`))
	result, err := fetchStoreImageV2Tags(`docker.cnb.cool`, `liumou_site/gofix/gofix`)
	if err != nil {
		t.Fatalf("v2 接口拉取镜像 tag 失败: %v", err)
	}
	names := make([]string, 0, len(result.Tags))
	for _, tag := range result.Tags {
		names = append(names, tag.Name)
	}
	t.Logf("v2 镜像 tag: %v (source=%s platform=%s)", names, result.Source, result.Platform)
	if len(result.Tags) == 0 {
		t.Fatal("v2 接口应返回可用镜像 tag")
	}
}

// TestLiveGofixAppVersionTags 端到端：Docker 应用版本取数 = 镜像标签，
// 项目 Git tag 不参与（gofix 仓库的 Git tag 与镜像 tag 脱节也不受影响）。
func TestLiveGofixAppVersionTags(t *testing.T) {
	t.Setenv(`GOPANEL_CNB_TOKEN`, liveCNBToken(t))
	repo := setupImageTagSyncEnv(t)
	if err := repo.Upsert(&storedata.App{
		RepoKey: `official`, Ident: `gofix`, Name: `GoFix`, Version: `0.1.12`,
		Type: `docker`,
		Spec: gofixSpecTOML,
	}); err != nil {
		t.Fatalf("写入 gofix 应用失败: %v", err)
	}
	repoKey, ident := `official`, `gofix`
	app, err := repo.GetBy(&storedata.AppQueryRequest{RepoKey: &repoKey, Ident: &ident})
	if err != nil || app == nil {
		t.Fatalf("读取 gofix 应用失败: %v", err)
	}
	result, err := storeAppVersionTags(app, nil, ``)
	if err != nil {
		t.Fatalf("gofix 版本取数失败: %v", err)
	}
	names := make([]string, 0, len(result.Tags))
	for _, tag := range result.Tags {
		names = append(names, tag.Name)
	}
	t.Logf("gofix 安装版本列表: %v (source=%s)", names, result.Source)
	if result.Source != storeTagSourceRegistry || len(result.Tags) == 0 {
		t.Fatalf("应返回镜像标签列表: %+v", result)
	}
	// 全链路：安装向导版本列表接口
	list, err := (&StoreService{}).AppRepoTags(app.Id)
	if err != nil {
		t.Fatalf("AppRepoTags 失败: %v", err)
	}
	if list.Warning != `` {
		t.Fatalf("不应出现降级告警: %s", list.Warning)
	}
	if len(list.Tags) == 0 {
		t.Fatal("安装向导版本列表应为镜像标签")
	}
	t.Logf("AppRepoTags 返回 %d 个版本，默认选中 %s", len(list.Tags), list.Tags[0].Name)
}

// TestLiveGofixSyncImageTag 同步落库：image_tag 写入镜像最新 tag。
func TestLiveGofixSyncImageTag(t *testing.T) {
	t.Setenv(`GOPANEL_CNB_TOKEN`, liveCNBToken(t))
	repo := setupImageTagSyncEnv(t)
	if err := repo.Upsert(&storedata.App{
		RepoKey: `official`, Ident: `gofix`, Name: `GoFix`, Version: `0.1.12`,
		Type: `docker`,
		Spec: gofixSpecTOML,
	}); err != nil {
		t.Fatalf("写入 gofix 应用失败: %v", err)
	}
	spec, err := ParseStoreApp([]byte(gofixSpecTOML))
	if err != nil {
		t.Fatalf("解析描述失败: %v", err)
	}
	(&StoreService{}).refreshStoreImageTag(`official`, spec)
	repoKey, ident := `official`, `gofix`
	app, err := repo.GetBy(&storedata.AppQueryRequest{RepoKey: &repoKey, Ident: &ident})
	if err != nil || app == nil {
		t.Fatalf("读取 gofix 应用失败: %v", err)
	}
	got := app.ImageTag
	t.Logf("同步落库 image_tag = %q", got)
	if got == `` {
		t.Fatal("同步应写入镜像最新 tag")
	}
	if !isStoreVersionTag(got) {
		t.Fatalf("落库的应为版本形镜像 tag，实际 %q", got)
	}
}
