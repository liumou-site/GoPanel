// store_repo_official_test.go 官方商店仓库源识别。
package service

import (
	"testing"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
)

// TestIsOfficialStoreRepo 官方身份：落库标记或固定 KEY 任一命中即认官方。
func TestIsOfficialStoreRepo(t *testing.T) {
	cases := []struct {
		name string
		repo *storedata.Repo
		want bool
	}{
		{name: `落库标记`, repo: &storedata.Repo{Official: `1`}, want: true},
		{name: `KEY 兜底（历史数据漏标）`, repo: &storedata.Repo{Key: OfficialStoreKey}, want: true},
		{name: `用户自建仓库`, repo: &storedata.Repo{Key: `mystore`}, want: false},
		{name: `空仓库`, repo: nil, want: false},
	}
	for _, c := range cases {
		if got := isOfficialStoreRepo(c.repo); got != c.want {
			t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, got)
		}
	}
}
