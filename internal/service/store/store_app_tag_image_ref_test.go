// store_app_tag_image_ref_test.go 安装向导切换镜像源后的版本刷新：
// 必须按当前选择的镜像地址取 tag，不能回落到应用默认镜像的快照。
package service

import (
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestAppRepoTagsWithImageUsesSelectedMirror(t *testing.T) {
	// 本包有后台同步协程；这里显式断言按所选镜像取 tag 不会留下协程
	defer func() {
		goleak.VerifyNone(t,
			goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
			goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
			// 测试库连接池的内部清理协程，随库关闭退出，不属于本次取数逻辑
			goleak.IgnoreAnyFunction("database/sql.(*DB).connectionCleaner"),
			goleak.IgnoreAnyFunction("database/sql.(*DB).connectionOpener"),
		)
	}()
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`docker.cnb.cool/demo/dbx`))

	original := storeImageV2TagFetcher
	t.Cleanup(func() { storeImageV2TagFetcher = original })
	var gotHost, gotPath string
	storeImageV2TagFetcher = func(host, path string) (*StoreRepoTagsResult, error) {
		gotHost, gotPath = host, path
		return newStoreRepoTagsResult(`https://`+host+`/`+path, `registry`, storeTagSourceRegistry,
			[]StoreRepoTag{{Name: `0.6.73-beta.20261120.1`}}), nil
	}

	result, err := (&StoreService{}).AppRepoTagsWithImage(app.Id, `docker.1ms.run/dbxio/dbx:0.6.73-beta.20261120.1`)
	if err != nil {
		t.Fatalf("按所选镜像取 tag 失败: %v", err)
	}
	if strings.Compare(gotHost, `docker.1ms.run`) != 0 || strings.Compare(gotPath, `dbxio/dbx`) != 0 {
		t.Fatalf("应查询所选镜像源: host=%q path=%q", gotHost, gotPath)
	}
	if len(result.Tags) == 0 || strings.Compare(result.Tags[0].Name, `0.6.73-beta.20261120.1`) != 0 {
		t.Fatalf("tag 列表不符: %+v", result.Tags)
	}
	if last := result.Tags[len(result.Tags)-1]; strings.Compare(last.Name, `latest`) != 0 {
		t.Fatalf("容器镜像应保留 latest: %+v", result.Tags)
	}
}
