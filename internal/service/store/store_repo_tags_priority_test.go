// store_repo_tags_priority_test.go Docker Hub tag 取数优先方式的编排回归：
// 商店设置决定候选入口顺序（加速站点优先 / 直连优先 / 仅加速站点），以及
// 面板镜像站未配置时默认取加速源里的首个可用站点。
package service

import (
	"errors"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// hubTagEnv 一次编排测试的环境：记录实际请求的基址，并把取数桩成失败 /
// 指定基址成功，避免请求真实镜像仓库。
type hubTagEnv struct {
	bases []string
}

// newHubTagEnv 替换镜像站 / 兜底站点 / 优先方式 / v2 取数四个入口，测试结束还原。
// 取数桩默认全部失败；调用 succeedOn 指定某个基址成功。
func newHubTagEnv(t *testing.T, mirror, auto, priority string) *hubTagEnv {
	t.Helper()
	origPool, origAuto := storeImagePanelPool, storeImageAutoMirrorHosts
	origPriority, origFrom := storeHubTagPriority, storeImageV2From
	t.Cleanup(func() {
		storeImagePanelPool, storeImageAutoMirrorHosts = origPool, origAuto
		storeHubTagPriority, storeImageV2From = origPriority, origFrom
	})
	storeImagePanelPool = func() ([]string, bool) {
		if strings.Compare(mirror, ``) == 0 {
			return nil, false
		}
		return []string{mirror}, true
	}
	storeImageAutoMirrorHosts = func() []string {
		if strings.Compare(auto, ``) == 0 {
			return nil
		}
		return []string{auto}
	}
	storeHubTagPriority = func() string { return priority }
	env := &hubTagEnv{}
	env.failAll()
	return env
}

// failAll 让所有候选取数失败（记录请求基址）。
func (e *hubTagEnv) failAll() {
	e.bases = nil
	storeImageV2From = func(base, _, _ string) (*StoreRepoTagsResult, error) {
		e.bases = append(e.bases, base)
		return nil, errors.New(`unreachable`)
	}
}

// succeedOn 指定某个基址取数成功，其余失败（返回函数用于重置记录）。
func (e *hubTagEnv) succeedOn(base string) {
	e.bases = nil
	storeImageV2From = func(got, _, _ string) (*StoreRepoTagsResult, error) {
		e.bases = append(e.bases, got)
		if strings.Compare(got, base) == 0 {
			return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: `1.27`}}}, nil
		}
		return nil, errors.New(`unreachable`)
	}
}

// TestStoreHubTagPriorityMirrorFirstDefault 默认口径：加速站点优先、直连兜底；
// 加速站点命中时不再请求直连，两侧都失败时合并原因并点名入口。
func TestStoreHubTagPriorityMirrorFirstDefault(t *testing.T) {
	env := newHubTagEnv(t, `docker.1ms.run`, ``, settingsdata.StoreHubTagPriorityMirrorFirst)

	env.succeedOn(`https://docker.1ms.run`)
	result, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err != nil || result == nil || len(result.Tags) != 1 {
		t.Fatalf("加速站点命中应取到 tag: result=%+v err=%v", result, err)
	}
	if len(env.bases) != 1 || strings.Compare(env.bases[0], `https://docker.1ms.run`) != 0 {
		t.Fatalf("加速站点命中时不应回落直连，实际: %v", env.bases)
	}

	env.succeedOn(`https://registry-1.docker.io`)
	if _, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`); err != nil {
		t.Fatalf("加速站点失败应回落直连: %v", err)
	}
	if len(env.bases) != 2 || strings.Compare(env.bases[0], `https://docker.1ms.run`) != 0 || strings.Compare(env.bases[1], `https://registry-1.docker.io`) != 0 {
		t.Fatalf("应先加速站点后直连，实际: %v", env.bases)
	}

	env.failAll()
	_, err = fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err == nil || !strings.Contains(err.Error(), `均不可用`) ||
		!strings.Contains(err.Error(), `docker.1ms.run`) || !strings.Contains(err.Error(), `registry-1.docker.io`) {
		t.Fatalf("两侧都失败应点明入口: %v", err)
	}
}

// TestStoreHubTagPriorityDirectFirst 直连优先：先官方、失败再由加速站点兜底。
func TestStoreHubTagPriorityDirectFirst(t *testing.T) {
	env := newHubTagEnv(t, `docker.1ms.run`, ``, settingsdata.StoreHubTagPriorityDirectFirst)

	env.succeedOn(`https://registry-1.docker.io`)
	if _, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`); err != nil {
		t.Fatalf("直连可达时不应再走加速站点: %v", err)
	}
	if len(env.bases) != 1 || strings.Compare(env.bases[0], `https://registry-1.docker.io`) != 0 {
		t.Fatalf("直连优先应只请求官方入口，实际: %v", env.bases)
	}

	env.succeedOn(`https://docker.1ms.run`)
	if _, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`); err != nil {
		t.Fatalf("直连失败应由加速站点兜底: %v", err)
	}
	if len(env.bases) != 2 || strings.Compare(env.bases[0], `https://registry-1.docker.io`) != 0 || strings.Compare(env.bases[1], `https://docker.1ms.run`) != 0 {
		t.Fatalf("应先直连后加速站点，实际: %v", env.bases)
	}
}

// TestStoreHubTagPriorityMirrorOnly 仅加速站点：不浪费直连超时；没有可用
// 加速站点时直接报错并给出可操作提示。
func TestStoreHubTagPriorityMirrorOnly(t *testing.T) {
	env := newHubTagEnv(t, `docker.1ms.run`, ``, settingsdata.StoreHubTagPriorityMirrorOnly)
	env.failAll()
	_, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if err == nil {
		t.Fatal("仅加速站点模式下失败应报错")
	}
	if len(env.bases) != 1 || strings.Compare(env.bases[0], `https://docker.1ms.run`) != 0 {
		t.Fatalf("仅加速站点模式不应请求直连，实际: %v", env.bases)
	}

	// 未配置镜像站也没有可用加速源：不发请求，直接提示去「镜像加速」页配置
	env = newHubTagEnv(t, ``, ``, settingsdata.StoreHubTagPriorityMirrorOnly)
	if _, err = fetchStoreImageV2Tags(`docker.io`, `library/nginx`); err == nil ||
		!strings.Contains(err.Error(), `仅加速站点`) || !strings.Contains(err.Error(), `镜像加速`) {
		t.Fatalf("无可用加速站点应提示配置: %v", err)
	}
	if len(env.bases) != 0 {
		t.Fatalf("无可用加速站点不应发起请求，实际: %v", env.bases)
	}
}

// TestStoreHubTagAutoMirrorForDockerHub 面板镜像站未配置时默认取加速源里
// 首个可用站点：开箱即走加速站点，已配置时面板镜像站优先。
func TestStoreHubTagAutoMirrorForDockerHub(t *testing.T) {
	env := newHubTagEnv(t, ``, `docker.1ms.run`, settingsdata.StoreHubTagPriorityMirrorFirst)
	env.failAll()
	if _, err := fetchStoreImageV2Tags(`docker.io`, `library/nginx`); err == nil {
		t.Fatal("两侧都失败应报错")
	}
	if len(env.bases) != 2 || strings.Compare(env.bases[0], `https://docker.1ms.run`) != 0 || strings.Compare(env.bases[1], `https://registry-1.docker.io`) != 0 {
		t.Fatalf("未配置镜像站时应默认先走加速源站点，实际: %v", env.bases)
	}

	// 面板镜像池已手动配置：严格按池内站点取数，失败后直接回落直连（不再混入自动站点）
	env = newHubTagEnv(t, `docker.1panel.live`, `docker.1ms.run`, settingsdata.StoreHubTagPriorityMirrorFirst)
	env.failAll()
	_, _ = fetchStoreImageV2Tags(`docker.io`, `library/nginx`)
	if len(env.bases) != 2 || strings.Compare(env.bases[0], `https://docker.1panel.live`) != 0 || strings.Compare(env.bases[1], `https://registry-1.docker.io`) != 0 {
		t.Fatalf("自定义镜像池失败后应直接回落直连，实际: %v", env.bases)
	}
}

// TestStoreHubTagPriorityNonHubDirectOnly 非 Docker Hub 仓库（GHCR / CNB）
// 不受优先方式与加速站点影响，始终直连自身域名。
func TestStoreHubTagPriorityNonHubDirectOnly(t *testing.T) {
	env := newHubTagEnv(t, `docker.1ms.run`, `docker.1ms.run`, settingsdata.StoreHubTagPriorityMirrorFirst)
	env.failAll()
	_, _ = fetchStoreImageV2Tags(`ghcr.io`, `user/app`)
	if len(env.bases) != 1 || strings.Compare(env.bases[0], `https://ghcr.io`) != 0 {
		t.Fatalf("GHCR 应只直连自身域名，实际: %v", env.bases)
	}
}
