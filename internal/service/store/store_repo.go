package service

import (
	"context"
	"fmt"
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
	Ident      string `toml:"ident"`       // 应用标识
	Name       string `toml:"name"`        // 应用展示名
	File       string `toml:"file"`        // 描述文件路径（相对商店仓库或绝对地址；空=按 ident 推断）
	ConfigType string `toml:"config_type"` // 配置注册类型：auto（默认）/ store / repository
}

// StoreRaw 拉取到的原始文件（索引或应用描述）
type StoreRaw struct {
	BaseURL string    // 应用相对路径的解析基准
	Data    []byte    // 文件原始内容
	ModTime time.Time // 文件修改时间（本地目录取 mtime，远端取 Last-Modified，取不到为零值）
}

// loadStoreIndexAt 从浅克隆缓存（localRoot 非空）或仓库源加载索引文件。
func (s *StoreService) loadStoreIndexAt(ctx context.Context, repo *storedata.Repo,
	localRoot string) (*StoreIndex, *StoreRaw, error) {
	raw, err := s.fetchStoreFileAt(ctx, repo, ``, localRoot)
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

// fetchStoreFileAt 优先从浅克隆缓存（localRoot 非空）读取仓库内文件；
// 应用自注册的绝对地址仍走 HTTP，确保远端自注册条目不被缓存目录遮蔽。
func (s *StoreService) fetchStoreFileAt(ctx context.Context, repo *storedata.Repo,
	rel, localRoot string) (*StoreRaw, error) {
	if isStoreRemoteURL(rel) {
		target := normalizeStoreConfigURL(rel)
		data, modTime, err := httpGetBytesContext(ctx, target)
		if err != nil {
			return nil, err
		}
		return &StoreRaw{BaseURL: target, Data: data, ModTime: modTime}, nil
	}
	if strings.Compare(localRoot, ``) != 0 {
		return readStoreFileFromDir(localRoot, rel)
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
	return readStoreFileFromDir(repo.URL, rel)
}

// readStoreFileFromDir 从本地目录（仓库源目录或浅克隆缓存）读取索引/应用描述。
func readStoreFileFromDir(dir, rel string) (*StoreRaw, error) {
	absDir, err := filepath.Abs(strings.TrimRight(strings.TrimSpace(dir), `/`))
	if err != nil {
		return nil, berrors.ErrInvalidInput
	}
	file, err := storeRepoFilePath(absDir, rel)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- 路径为商店仓库清单文件（工作目录内固定文件名）
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf(`读取仓库文件 %s 失败: %w`, file, err)
	}
	return &StoreRaw{BaseURL: absDir, Data: data, ModTime: storeFileModTime(file)}, nil
}

// storeRepoFilePath 拼出仓库内文件路径，并拒绝越出仓库根的相对路径与符号链接，
// 避免远端索引用 ../ 或软链读取缓存目录之外的本地文件。
func storeRepoFilePath(absDir, rel string) (string, error) {
	file := filepath.Join(absDir, storeIndexFile)
	if strings.Compare(rel, ``) != 0 {
		file = filepath.Join(absDir, filepath.FromSlash(rel))
	}
	resolved := file
	if real, err := filepath.EvalSymlinks(file); err == nil {
		resolved = real
	}
	sub, err := filepath.Rel(absDir, resolved)
	if err != nil || strings.Compare(sub, `..`) == 0 || strings.HasPrefix(sub, `..`+string(os.PathSeparator)) {
		return ``, fmt.Errorf(`仓库文件 %s 越出仓库根目录`, rel)
	}
	return file, nil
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
		if strings.Compare(rel, ``) == 0 {
			rel = storeIndexFile
		}
		return prefix + cnbRawSegment + ref + `/` + rel
	}
	if target, ok := resolveCNBRepoURL(base, branch, rel); ok {
		return target
	}
	if strings.Compare(rel, ``) == 0 {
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
	if len(segs) < 2 || strings.Compare(segs[0], ``) == 0 || strings.Compare(segs[1], ``) == 0 {
		return ``, false
	}
	if strings.Compare(strings.TrimSpace(branch), ``) == 0 {
		branch = defaultStoreBranch
	}
	if strings.Compare(rel, ``) == 0 {
		rel = storeIndexFile
	}
	return u.Scheme + `://` + u.Host + `/` + repoPath + cnbRawSegment +
		strings.TrimSpace(branch) + `/` + rel, true
}

// trimStoreIndexFile 去掉路径末尾的索引文件名（含前后多余斜杠）
func trimStoreIndexFile(sub string) string {
	switch {
	case strings.Compare(sub, storeIndexFile) == 0:
		return ``
	case strings.HasSuffix(sub, `/`+storeIndexFile):
		return strings.TrimSuffix(sub, `/`+storeIndexFile)
	default:
		return strings.Trim(sub, `/`)
	}
}

// logStoreWarn 统一记录商店同步过程中的非致命异常
func logStoreWarn(msg string, repo *storedata.Repo, err error) {
	logger.Warn(msg, zap.String(`url`, repo.URL), zap.Error(err))
}
