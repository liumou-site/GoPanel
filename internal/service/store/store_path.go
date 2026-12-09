// store_path.go 应用落盘路径换算。
//
// 安装记录里的 WorkDir / EnvFile 落库时是**相对路径**（`data/store/<repo>/<ident>`，
// 相对面板进程工作目录），文件管理跳转 / 目录判断都需要绝对路径，这里统一换算。
//
// 仓库键（App.RepoKey）即仓库源的唯一 KEY（store_repo.key，安全目录段），
// 工作目录直接按 `<root>/<key>/<ident>` 拼接；storeRepoDirSegment 兜底把
// 历史 URL 形态的键（未迁移数据）换算为安全段——URL 里的 `://` 进入目录名后，
// 冒号会被 Docker 卷规格当作分隔符、filepath.Join 的 Clean 又会把 `//` 折成
// `/`，产生 `data/store/https:/cnb.cool/...` 这类非法路径（容器创建即报
// invalid volume specification）。
package service

import (
	"hash/fnv"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// absStorePath 把商店侧的落盘路径换算为绝对路径（已是绝对路径时原样返回）
func absStorePath(p string) string {
	p = strings.TrimSpace(p)
	if strings.Compare(p, ``) == 0 {
		return ``
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

// storeAppWorkDir 商店应用的工作目录 `<root>/<仓库目录段>/<ident>`。
// 同一仓库键换算结果恒定，升级 / 重新配置仍落回同一目录。
func storeAppWorkDir(root, repoKey, ident string) string {
	return filepath.Join(root, storeRepoDirSegment(repoKey), ident)
}

// storeAppWorkDirOf 按应用记录换算工作目录（buildInstallPlan 使用）
func storeAppWorkDirOf(root string, app *storedata.App) string {
	return storeAppWorkDir(root, app.RepoKey, app.Ident)
}

// storeAppEnvFileOf 按应用记录换算明文变量文件路径
// （统一规范：应用工作目录下的 .env，见 docs/store/env-file.md）
func storeAppEnvFileOf(root string, app *storedata.App) string {
	return filepath.Join(storeAppWorkDirOf(root, app), envfile.FileName)
}

// storeRepoDirSegmentMaxLen 目录段长度上限（超过会被截断并追加短哈希）
const storeRepoDirSegmentMaxLen = 96

// storeRepoDirSegment 把仓库键换算为单一的文件系统与 Docker 卷规格都安全的目录段。
// 常规路径下仓库键已经是唯一 KEY（安全段，原样通过）；这里兜底处理两类历史形态：
//   - 远端键（http/https URL）：取「主机 + 路径」（去掉末尾 index.toml、查询串与
//     锚点）折叠非法字符，避免 `://` 混入目录名破坏 Docker 卷规格；
//   - 本地目录键（绝对路径）：原样返回，维持既有目录结构。
func storeRepoDirSegment(repoKey string) string {
	key := strings.TrimSpace(repoKey)
	if strings.Compare(key, ``) == 0 {
		return `unknown-repo`
	}
	if !isStoreRemoteURL(key) {
		return key
	}
	name := key
	if u, err := url.Parse(key); err == nil && strings.Compare(u.Host, ``) != 0 {
		name = u.Host + strings.TrimRight(u.Path, `/`)
	}
	name = strings.ToLower(name)
	name = strings.TrimSuffix(name, `/`+storeIndexFile)
	if folded := foldStoreDirName(name); strings.Compare(folded, ``) != 0 {
		return folded
	}
	return `remote-repo`
}

// storeRepoKeyPattern 唯一 KEY 字符集与长度：1-120 位，仅允许字母、数字与 . _ -
// （可作为单级目录名，且不含 Docker 卷分隔符；服务层统一转小写后校验）
var storeRepoKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,119}$`)

// storeRepoKeyValid 校验唯一 KEY：字符集与长度之外，同一符号（. _ -）不得连续出现
// （如 a--b / a..b / a__b 非法；RE2 正则不支持反向引用，此处程序化判断）
func storeRepoKeyValid(key string) bool {
	if !storeRepoKeyPattern.MatchString(key) {
		return false
	}
	for i := 1; i < len(key); i++ {
		if key[i] == key[i-1] && strings.ContainsRune(`._-`, rune(key[i])) {
			return false
		}
	}
	return true
}

// storeRepoKeySlug 唯一 KEY 自动生成：远端地址取「主机 + 路径」（去掉末尾
// index.toml），本地目录取绝对路径，统一折叠非法字符。结果恒定：
// 同一地址重复生成得到同一 KEY。
func storeRepoKeySlug(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 {
		return ``
	}
	name := raw
	if isStoreRemoteURL(raw) {
		if u, err := url.Parse(raw); err == nil && strings.Compare(u.Host, ``) != 0 {
			name = u.Host + strings.TrimRight(u.Path, `/`)
		}
	} else if abs, err := filepath.Abs(raw); err == nil {
		name = abs
	}
	name = strings.ToLower(name)
	name = strings.TrimSuffix(name, `/`+storeIndexFile)
	return foldStoreDirName(name)
}

// foldStoreDirName 把目录名折叠为安全形态：仅保留字母数字与 . _ -，
// 其余字符（含 : / \ 空格与中文）折叠为 _，连续出现的符号收敛为单个 _，
// 修剪首尾，超长截断并追加原名的 FNV 短哈希防撞目录。
func foldStoreDirName(name string) string {
	folded := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		default:
			return '_'
		}
	}, name)
	folded = collapseStoreSymbolRuns(folded)
	folded = strings.Trim(folded, `_-.`)
	if strings.Compare(folded, ``) == 0 {
		return ``
	}
	if len(folded) <= storeRepoDirSegmentMaxLen {
		return folded
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return folded[:storeRepoDirSegmentMaxLen] + `-` + strconv.FormatUint(uint64(h.Sum32()), 36)
}

// collapseStoreSymbolRuns 把连续出现的符号（. _ -）收敛为首个符号：
// a__b → a_b、a._b → a_b，保证生成的目录段 / KEY 没有连续符号
func collapseStoreSymbolRuns(s string) string {
	var b strings.Builder
	prevSymbol := false
	for _, r := range s {
		isSymbol := strings.ContainsRune(`._-`, r)
		if isSymbol && prevSymbol {
			continue
		}
		b.WriteRune(r)
		prevSymbol = isSymbol
	}
	return b.String()
}
