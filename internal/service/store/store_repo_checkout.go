package service

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeRepoCacheSubdir 仓库源浅克隆缓存目录（data/store/.repo-cache）。
const storeRepoCacheSubdir = `.repo-cache`

// prepareStoreRepoCheckout 在需要时把远端仓库浅克隆到本地缓存并返回目录。
// 非 Git 仓库源（静态索引、单文件直链、Release 附件）返回空目录，调用方继续走 HTTP。
func (s *StoreService) prepareStoreRepoCheckout(ctx context.Context, repo *storedata.Repo,
	logf func(string, ...any)) string {
	src, ok := storeRepoCheckoutOf(repo)
	if !ok {
		return ``
	}
	dir, err := s.checkoutStoreRepo(ctx, storedata.CheckoutRepoParams{
		Repo: repo, Source: src, Root: s.storeRepoCacheRoot(), Logf: logf,
	})
	if err != nil {
		if logf != nil {
			logf(`⚠ 仓库浅克隆失败，回退逐文件拉取：%v`, err)
		}
		logStoreWarn(`仓库浅克隆失败`, repo, err)
		return ``
	}
	return dir
}

// storeRepoCacheRoot 仓库浅克隆缓存根目录。
func (s *StoreService) storeRepoCacheRoot() string {
	return filepath.Join(s.storeWorkRoot(), storeRepoCacheSubdir)
}

// checkoutStoreRepo 浅克隆到缓存根目录下的仓库专属目录，整次覆盖旧缓存。
func (s *StoreService) checkoutStoreRepo(ctx context.Context, p storedata.CheckoutRepoParams) (string, error) {
	if err := os.MkdirAll(p.Root, 0o750); err != nil {
		return ``, fmt.Errorf(`创建仓库缓存目录失败：%w`, err)
	}
	tmp, err := os.MkdirTemp(p.Root, `.checkout-`)
	if err != nil {
		return ``, fmt.Errorf(`创建浅克隆临时目录失败：%w`, err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if p.Logf != nil {
		p.Logf(`浅克隆仓库：%s（分支 %s，深度 1）`, p.Source.URL, p.Source.Branch)
	}
	started := time.Now()
	cloneDir := filepath.Join(tmp, `repo`)
	if err := cloneStoreRepo(ctx, p.Source, cloneDir); err != nil {
		return ``, err
	}
	storeRoot := cloneDir
	if strings.Compare(p.Source.Subdir, ``) != 0 {
		storeRoot = filepath.Join(cloneDir, filepath.FromSlash(p.Source.Subdir))
		if info, statErr := os.Stat(storeRoot); statErr != nil || !info.IsDir() {
			return ``, fmt.Errorf(`仓库子目录 %s 不存在`, p.Source.Subdir)
		}
	}
	target := filepath.Join(p.Root, storeRepoCacheKey(p.Repo))
	if err := os.RemoveAll(target); err != nil {
		return ``, fmt.Errorf(`清理旧仓库缓存失败：%w`, err)
	}
	if err := os.Rename(storeRoot, target); err != nil {
		return ``, fmt.Errorf(`写入仓库缓存失败：%w`, err)
	}
	if p.Logf != nil {
		p.Logf(`仓库浅克隆完成，耗时 %s`, time.Since(started).Round(time.Millisecond))
	}
	return target, nil
}

// cloneStoreRepo 执行 depth=1、单分支克隆。本地目录不启用浅克隆（git 协议不支持）。
func cloneStoreRepo(ctx context.Context, src storedata.CheckoutSource, dir string) error {
	opts := &git.CloneOptions{
		URL:           src.URL,
		ReferenceName: plumbing.NewBranchReferenceName(src.Branch),
		SingleBranch:  true,
		Tags:          git.NoTags,
	}
	if isRemoteGitURL(src.URL) {
		opts.Depth = 1
	}
	if _, err := git.PlainCloneContext(ctx, dir, false, opts); err != nil {
		return fmt.Errorf(`浅克隆 %s 失败：%w`, src.URL, err)
	}
	return nil
}

// storeRepoCheckoutOf 判断远端地址是否可按 Git 仓库克隆，并拆出分支与子目录。
func storeRepoCheckoutOf(repo *storedata.Repo) (storedata.CheckoutSource, bool) {
	if repo == nil || !isStoreRemoteURL(repo.URL) {
		return storedata.CheckoutSource{}, false
	}
	u, err := url.Parse(strings.TrimSpace(repo.URL))
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return storedata.CheckoutSource{}, false
	}
	path := strings.TrimSuffix(u.Path, `/`)
	// cnb/目录页形式：<仓库根>/-/tree/<分支>[/<子目录>]
	if idx := strings.Index(path, cnbTreeSegment); idx >= 0 {
		rest := strings.TrimPrefix(path[idx:], cnbTreeSegment)
		branch, subdir, _ := strings.Cut(rest, `/`)
		subdir = cleanStoreSubdir(subdir)
		if strings.Compare(branch, ``) == 0 || strings.Compare(subdir, `..`) == 0 {
			return storedata.CheckoutSource{}, false
		}
		u.Path = path[:idx]
		u.RawQuery, u.Fragment = ``, ``
		return storedata.CheckoutSource{URL: u.String(), Branch: branch, Subdir: subdir}, true
	}
	// 已指向具体文件：静态直链、blob/raw、Release 附件均不能按仓库根克隆
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, `.toml`) ||
		strings.Contains(lower, `/-/releases/download/`) ||
		strings.Contains(lower, `/-/blob/`) ||
		strings.Contains(lower, `/-/raw/`) ||
		strings.Contains(lower, `/-/git/raw/`) ||
		strings.Contains(lower, `/raw/`) ||
		strings.Contains(lower, `/blob/`) ||
		strings.Contains(lower, `/tree/`) {
		return storedata.CheckoutSource{}, false
	}
	if !isStoreGitHost(u.Hostname()) {
		return storedata.CheckoutSource{}, false
	}
	u.Path = path
	u.RawQuery, u.Fragment = ``, ``
	return storedata.CheckoutSource{URL: u.String(), Branch: storeRepoBranchLabel(repo)}, true
}

// storeRepoCacheKey 仓库缓存目录名（优先唯一 KEY，其次主键）。
func storeRepoCacheKey(repo *storedata.Repo) string {
	key := strings.TrimSpace(repo.Key)
	if strings.Compare(key, ``) == 0 {
		key = fmt.Sprintf(`id-%d`, repo.Id)
	}
	replacer := strings.NewReplacer(`/`, `_`, `\`, `_`, `:`, `_`, ` `, `_`)
	return replacer.Replace(key)
}

// cleanStoreSubdir 规范化目录页携带的仓库内子目录；越界返回 ".."。
func cleanStoreSubdir(sub string) string {
	sub = strings.Trim(strings.TrimSpace(sub), `/`)
	if strings.Compare(sub, ``) == 0 {
		return ``
	}
	cleaned := filepath.ToSlash(filepath.Clean(sub))
	if strings.Compare(cleaned, `..`) == 0 || strings.HasPrefix(cleaned, `../`) {
		return `..`
	}
	return cleaned
}

// isRemoteGitURL 判断克隆来源是否需要浅克隆参数（file:// 与本地路径不支持 depth）。
func isRemoteGitURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return strings.Compare(u.Scheme, `http`) == 0 || strings.Compare(u.Scheme, `https`) == 0 || strings.Compare(u.Scheme, `ssh`) == 0 || strings.Compare(u.Scheme, `git`) == 0
}

// isStoreGitHost 常见代码托管平台（这些平台的仓库根地址可按 Git 克隆）。
func isStoreGitHost(host string) bool {
	host = strings.ToLower(host)
	for _, known := range []string{`cnb.cool`, `github.com`, `gitee.com`, `gitlab.com`, `gitcode.com`, `bitbucket.org`} {
		if strings.Compare(host, known) == 0 || strings.HasSuffix(host, `.`+known) {
			return true
		}
	}
	return false
}
