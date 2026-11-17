package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/pelletier/go-toml/v2"
	"go.uber.org/zap"
)

// storeHTTPTimeout 单次远端请求超时（索引 + 单个应用文件）。
// 源级总超时由 storeSourceTimeout 控制（120 秒），本值只负责兜住单次请求。
const storeHTTPTimeout = 120 * time.Second

// storeIndexFile 仓库根目录的索引文件名
const storeIndexFile = `index.toml`

// 代码托管平台（cnb.cool）地址片段：
// 目录页 /-/tree/<分支>/ 会被换算为原始内容地址 /-/git/raw/<分支>/，
// 因为 cnb 的 /-/raw/ 只返回网页外壳，原始内容须走 /-/git/raw/。
const (
	cnbTreeSegment = `/-/tree/`
	cnbRawSegment  = `/-/git/raw/`
)

// defaultStoreBranch 仓库源未指定分支时的缺省分支（与 model.Repo.ApplyDefaults 一致）
const defaultStoreBranch = `main`

// StoreIndex 仓库索引（中心商店或任意第三方符合规范的仓库根 index.toml）
type StoreIndex struct {
	Schema      string       `toml:"schema"`      // 索引 schema 版本
	Key         string       `toml:"key"`         // 仓库唯一 KEY（appid）：应用登记与安装目录的依据，面板只读采用
	Name        string       `toml:"name"`        // 仓库源名称
	Description string       `toml:"description"` // 仓库源描述
	Homepage    string       `toml:"homepage"`    // 仓库源主页
	Apps        []StoreEntry `toml:"apps"`        // 索引中的应用条目
}

// StoreEntry 索引中的应用条目（应用元数据均来自 app TOML，此处仅做清单与覆盖）
type StoreEntry struct {
	Ident string `toml:"ident"` // 应用标识
	Name  string `toml:"name"`  // 应用展示名
	File  string `toml:"file"`  // 描述文件相对路径（空=按 ident 推断）
}

// StoreRaw 拉取到的原始文件（索引或应用描述）
type StoreRaw struct {
	BaseURL string    // 应用相对路径的解析基准
	Data    []byte    // 文件原始内容
	ModTime time.Time // 文件修改时间（本地目录取 mtime，远端取 Last-Modified，取不到为零值）
}

// loadStoreIndex 拉取并解析某个仓库源的索引文件（无源级超时的兼容入口）。
func (s *StoreService) loadStoreIndex(repo *storedata.Repo) (*StoreIndex, *StoreRaw, error) {
	return s.loadStoreIndexContext(context.Background(), repo)
}

// loadStoreIndexContext 在给定上下文内拉取并解析索引文件。
func (s *StoreService) loadStoreIndexContext(ctx context.Context, repo *storedata.Repo) (*StoreIndex, *StoreRaw, error) {
	raw, err := s.fetchStoreFileContext(ctx, repo, ``)
	if err != nil {
		return nil, nil, err
	}
	idx := &StoreIndex{}
	if err := toml.Unmarshal(raw.Data, idx); err != nil {
		return nil, nil, fmt.Errorf(`解析仓库索引失败: %w`, err)
	}
	if len(idx.Apps) == 0 {
		return nil, raw, fmt.Errorf(`仓库索引 %s 中未定义任何应用`, storeIndexFile)
	}
	return idx, raw, nil
}

// fetchStoreFile 拉取仓库源中的指定文件（兼容入口，不施加源级超时）。
func (s *StoreService) fetchStoreFile(repo *storedata.Repo, rel string) (*StoreRaw, error) {
	return s.fetchStoreFileContext(context.Background(), repo, rel)
}

// fetchStoreFileContext 在给定上下文内拉取仓库源中的指定文件（rel 为空表示索引文件）。
// rel 可以是仓库内相对路径，也可以是应用自注册文件（GoPanel.toml）的绝对地址，
// 后者用于「索引指向各应用仓库」的注册方式。
func (s *StoreService) fetchStoreFileContext(ctx context.Context, repo *storedata.Repo, rel string) (*StoreRaw, error) {
	if isStoreRemoteURL(rel) {
		data, modTime, err := httpGetBytesContext(ctx, rel)
		if err != nil {
			return nil, err
		}
		return &StoreRaw{BaseURL: rel, Data: data, ModTime: modTime}, nil
	}
	if repo.IsRemote() {
		base := repo.IndexURL()
		target := resolveStoreRemoteURL(base, repo.Branch, rel)
		data, modTime, err := httpGetBytesContext(ctx, target)
		if err != nil {
			return nil, err
		}
		return &StoreRaw{BaseURL: base, Data: data, ModTime: modTime}, nil
	}
	dir, err := filepath.Abs(strings.TrimRight(strings.TrimSpace(repo.URL), `/`))
	if err != nil {
		return nil, berrors.ErrInvalidInput
	}
	file := filepath.Join(dir, storeIndexFile)
	if rel != `` {
		file = filepath.Join(dir, filepath.FromSlash(rel))
	}
	// #nosec G304 -- 路径为商店仓库清单文件（工作目录内固定文件名）
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf(`读取仓库文件 %s 失败: %w`, file, err)
	}
	return &StoreRaw{BaseURL: dir, Data: data, ModTime: storeFileModTime(file)}, nil
}

// isStoreRemoteURL 判断索引条目是否为应用自注册文件的绝对地址
func isStoreRemoteURL(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lower, `http://`) || strings.HasPrefix(lower, `https://`)
}

// storeFileModTime 读取文件修改时间（失败返回零值，不阻断同步）
func storeFileModTime(file string) time.Time {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// resolveStoreRemoteURL 把仓库文件相对路径解析为远端绝对地址（rel 为空表示索引文件）。
// 需要同时兼容三类仓库地址：
//   - 静态直链（raw.githubusercontent 风格）：<仓库根>/<相对路径>
//   - 代码托管平台目录页（cnb 的 /-/tree/<分支> 形式）：换算为 /-/git/raw/<分支>/<相对路径>
//   - cnb 仓库根地址（https://cnb.cool/<多级命名空间>/<仓库>）：按仓库分支补全
//     /-/git/raw/<分支>/<相对路径>
//
// 说明：cnb.cool 的 /-/raw/ 只返回网页外壳，原始内容须走 /-/git/raw/，
// 故上述两类 cnb 地址统一换算为该形式，索引文件同样适用。
func resolveStoreRemoteURL(base string, branch string, rel string) string {
	rel = strings.TrimPrefix(path.Clean(`/`+rel), `/`)
	if idx := strings.Index(base, cnbTreeSegment); idx >= 0 {
		prefix := base[:idx]
		ref := strings.TrimSuffix(base[idx+len(cnbTreeSegment):], `/`+storeIndexFile)
		if rel == `` {
			rel = storeIndexFile
		}
		return prefix + cnbRawSegment + ref + `/` + rel
	}
	if target, ok := resolveCNBRepoURL(base, branch, rel); ok {
		return target
	}
	if rel == `` {
		return base
	}
	return strings.TrimSuffix(base, `/`+storeIndexFile) + `/` + rel
}

// resolveCNBRepoURL 解析 cnb 仓库地址（https://cnb.cool/<多级命名空间>/<仓库>），
// 按仓库分支补全原始内容地址：/<命名空间…>/<仓库>/-/git/raw/<分支>/<相对路径>。
//
// cnb 的命名空间层数不定（如 liumou_site/Panel/PanelStore 三级），无法从 URL 段数
// 反推「仓库」与「仓库内子路径」的边界，故整条路径即仓库地址；仓库内子路径请用
// 目录页形式（/-/tree/<分支>/<子路径>）表达。非 cnb 地址或路径不足两段时返回 ok=false。
func resolveCNBRepoURL(base string, branch string, rel string) (string, bool) {
	u, err := url.Parse(base)
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Host), `cnb.cool`) {
		return ``, false
	}
	repoPath := trimStoreIndexFile(strings.Trim(u.Path, `/`))
	segs := strings.Split(repoPath, `/`)
	if len(segs) < 2 || segs[0] == `` || segs[1] == `` {
		return ``, false
	}
	if strings.TrimSpace(branch) == `` {
		branch = defaultStoreBranch
	}
	if rel == `` {
		rel = storeIndexFile
	}
	return u.Scheme + `://` + u.Host + `/` + repoPath + cnbRawSegment +
		strings.TrimSpace(branch) + `/` + rel, true
}

// trimStoreIndexFile 去掉路径末尾的索引文件名（含前后多余斜杠）
func trimStoreIndexFile(sub string) string {
	switch {
	case sub == storeIndexFile:
		return ``
	case strings.HasSuffix(sub, `/`+storeIndexFile):
		return strings.TrimSuffix(sub, `/`+storeIndexFile)
	default:
		return strings.Trim(sub, `/`)
	}
}

// httpGetBytes 发起 GET 请求并读取完整响应体（兼容入口，不施加源级超时）。
func httpGetBytes(target string) ([]byte, time.Time, error) {
	return httpGetBytesContext(context.Background(), target)
}

// httpGetBytesContext 在给定上下文内发起 GET 请求并读取完整响应体
// （限制最大 4MiB，避免异常内容打爆内存）。同时返回响应的 Last-Modified
// （取不到返回零值），供「最后更新时间」回退使用。
func httpGetBytesContext(ctx context.Context, target string) ([]byte, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, storeHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp == nil {
		return nil, time.Time{}, fmt.Errorf(`请求 %s 失败: %w`, target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, time.Time{}, fmt.Errorf(`请求 %s 返回 HTTP %d`, target, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf(`读取 %s 响应失败: %w`, target, err)
	}
	return data, lastModifiedTime(resp.Header), nil
}

// lastModifiedTime 解析响应头的 Last-Modified（缺失或格式异常时返回零值）
func lastModifiedTime(header http.Header) time.Time {
	value := strings.TrimSpace(header.Get(`Last-Modified`))
	if value == `` {
		return time.Time{}
	}
	parsed, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// logStoreWarn 统一记录商店同步过程中的非致命异常
func logStoreWarn(msg string, repo *storedata.Repo, err error) {
	logger.Warn(msg, zap.String(`url`, repo.URL), zap.Error(err))
}
