// store_repo_auto_test.go 应用源每日自动更新：到期判定与单源重试边界。
package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestStoreRepoDue 只有从未同步或超过周期的源才需要自动更新。
func TestStoreRepoDue(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		repo *storedata.Repo
		want bool
	}{
		{name: "空源不更新", repo: nil, want: false},
		{name: "从未同步需要更新", repo: &storedata.Repo{LastSyncAt: 0}, want: true},
		{
			name: "未满一天不更新",
			repo: &storedata.Repo{LastSyncAt: uint(now.Add(-23 * time.Hour).Unix())},
			want: false,
		},
		{
			name: "满一天需要更新",
			repo: &storedata.Repo{LastSyncAt: uint(now.Add(-24 * time.Hour).Unix())},
			want: true,
		},
		{
			name: "上次同步时间在未来时不更新",
			repo: &storedata.Repo{LastSyncAt: uint(now.Add(time.Hour).Unix())},
			want: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := storeRepoDue(c.repo, now, StoreAutoSyncInterval); got != c.want {
				t.Fatalf("storeRepoDue() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestSyncRepoCancelStopsRetries 后台任务取消 / 强制终止时，同步链路立即停在当前
// 请求，不再重试剩余 3 次（否则用户点了终止还要等 8 分钟才真正结束）。
func TestSyncRepoCancelStopsRetries(t *testing.T) {
	newStoreTestEnv(t)

	var requests atomic.Int32
	entered := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte(`schema = "gopanel.store/v1"`))
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-entered
		cancel()
	}()
	repo := &storedata.Repo{
		Id: 2, Name: `取消测试源`, URL: server.URL, Branch: `main`, Enabled: `1`,
	}
	_, err := (&StoreService{}).syncRepoWithContext(ctx, repo, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回 context.Canceled，实际: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("取消后请求次数 = %d，want 1（不应重试）", got)
	}
}

// TestSyncRepoRetriesThenGivesUp 单源同步超时后按「首次 + 3 次重试」执行，
// 全部失败才返回错误并把失败原因落到仓库源状态。
func TestSyncRepoRetriesThenGivesUp(t *testing.T) {
	newStoreTestEnv(t)

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`schema = "gopanel.store/v1"`))
	}))
	defer server.Close()

	oldTimeout := storeSourceTimeout
	storeSourceTimeout = 50 * time.Millisecond
	t.Cleanup(func() { storeSourceTimeout = oldTimeout })

	repo := &storedata.Repo{
		Id:      1,
		Name:    `超时测试源`,
		URL:     server.URL,
		Branch:  `main`,
		Enabled: `1`,
	}
	if _, err := (&StoreService{}).SyncRepo(repo); err == nil {
		t.Fatal("单源持续超时应返回错误")
	}
	if got := requests.Load(); got != int32(storeSyncMaxRetries+1) {
		t.Fatalf("请求次数 = %d, want %d（首次 + %d 次重试）", got, storeSyncMaxRetries+1, storeSyncMaxRetries)
	}
}
