// store_app_tags.go 安装向导「安装版本」列表的取数入口（按应用 ID 查询）。
//
// 取数口径按部署类型分流（与 storeAppVersionTags 一致）：
//   - Docker 应用只认镜像标签：无需可识别的项目地址，镜像声明到哪个仓库
//     （CNB 制品库 / Docker Hub / 其它标准镜像源）就到那里查 tag；
//   - 二进制应用按项目 Git tag：repository 优先，未声明时用描述文件所在
//     仓库主页兜底（自注册方式）——不再要求 open_source，平台上的存量应用
//     因此也能在安装向导里选到上游最新 tag；
//   - 都取不到才降级（空列表 + warning，前端回退应用注册版本，不阻断安装）。
//
// 本地优先（2026-11-24 用户要求）：版本列表由每日任务同步到 store_app_tag，
// 安装向导直接读本地并展示「最后更新时间」，不必每次进页面都等一次远端请求：
//   - 快照在同步周期内 → 直接返回（零远端请求）；
//   - 没有快照（首次安装 / 新应用）→ 同步取一次，保证第一次就能选版本；
//   - 有快照但已过期 → 先返回旧列表，后台静默刷新，下次打开即最新；
//   - force=true（用户点「刷新版本」）→ 同步重新取数并更新快照。
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
)

// storeAppTagRefreshing 正在后台刷新快照的应用（避免并发请求重复触发同一轮刷新）。
var storeAppTagRefreshing sync.Map

// AppRepoTagsWithImage 按安装向导当前选择的镜像地址取版本列表。
// 镜像源参数变化后刷新必须以新源为准：应用快照不区分镜像源，这里直接查
// 所选镜像所在仓库，成功结果也不覆盖默认镜像的快照。
func (s *StoreService) AppRepoTagsWithImage(id uint, image string) (*StoreRepoTagsResult, error) {
	image = strings.TrimSpace(image)
	if strings.Compare(image, ``) == 0 {
		return s.AppRepoTags(id, false)
	}
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	if StoreIsOfflineApp(app) {
		return nil, fmt.Errorf("%w: 离线导入的应用不走平台版本列表，请按离线包版本安装", berrors.ErrInvalidInput)
	}
	spec, specErr := ParseStoreApp([]byte(app.Spec))
	if specErr != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, specErr)
	}
	if strings.Compare(storeAppVersionType(app, spec, ``), StoreTypeDocker) != 0 {
		return nil, fmt.Errorf("%w: 仅容器应用支持按镜像源刷新版本", berrors.ErrInvalidInput)
	}
	result, err := storeImageRefTags(image)
	if err != nil {
		return nil, err
	}
	return limitStoreRepoTags(result), nil
}

// AppRepoTags 拉取应用的平台版本列表（本地快照优先，过期后台刷新）。
// force=true 跳过本地快照同步重新取数：镜像源切换后手动刷新、或上一次因瞬时
// 网络异常拿到失败快照时使用。
func (s *StoreService) AppRepoTags(id uint, force bool) (*StoreRepoTagsResult, error) {
	return s.appRepoTagsTyped(id, force, ``)
}

// AppRepoTagsForType 按本次安装的部署类型取版本列表（多类型应用用）。
// 双形态应用（如 share-go 同时声明 docker + binary）的版本来源不同：
// Docker 取镜像仓库 tag，二进制取项目 Git tag（带 v 前缀）。安装向导切换
// 部署类型后必须用对应来源，否则二进制安装会用到镜像 tag（无 v），下载归档 404。
func (s *StoreService) AppRepoTagsForType(id uint, force bool, installType string) (*StoreRepoTagsResult, error) {
	return s.appRepoTagsTyped(id, force, strings.TrimSpace(installType))
}

// appRepoTagsTyped 按指定部署类型取版本列表（installType 为空时按应用主类型）。
func (s *StoreService) appRepoTagsTyped(id uint, force bool, installType string) (*StoreRepoTagsResult, error) {
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	if StoreIsOfflineApp(app) {
		return nil, fmt.Errorf("%w: 离线导入的应用不走平台版本列表，请按离线包版本安装", berrors.ErrInvalidInput)
	}
	spec, specErr := ParseStoreApp([]byte(app.Spec))
	if specErr != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, specErr)
	}
	// 显式指定的类型必须落在应用声明范围内，防止客户端传入任意值走错取数链路
	if strings.Compare(installType, ``) != 0 && !spec.HasType(installType) {
		return nil, fmt.Errorf("%w: 应用不支持安装类型 %q", berrors.ErrInvalidInput, installType)
	}
	installType = storeAppVersionType(app, spec, installType)
	// 只有二进制应用依赖项目地址；Docker 应用按镜像标签取数，与仓库地址无关
	if strings.Compare(installType, StoreTypeDocker) != 0 && strings.Compare(storeAppRepoURL(app), ``) == 0 {
		return nil, fmt.Errorf("%w: 该应用未提供可识别的项目地址（repository / 仓库主页），无法获取平台版本列表", berrors.ErrInvalidInput)
	}
	if force {
		// 手动刷新：清掉 60 秒进程内缓存，按当前链路重新取数并更新快照
		clearStoreAppTagCache(app, installType)
		return storeAppTagRefreshNow(app, spec, installType), nil
	}
	snapshot := storeAppTagSnapshotGet(app, installType)
	if storeAppTagSnapshotFresh(snapshot, app, time.Now()) {
		return storeAppTagSnapshotView(snapshot), nil
	}
	// 没有可用过成功的快照：同步取一次（首次打开安装向导不应该看到空列表）
	if snapshot == nil || snapshot.SyncedAt == 0 {
		return storeAppTagRefreshNow(app, spec, installType), nil
	}
	// 有旧列表但已过期：先给旧数据，后台刷新（不阻塞用户，下次打开即最新）
	s.refreshAppTagAsync(app, installType)
	view := storeAppTagSnapshotView(snapshot)
	return storeAppTagSnapshotWarn(view, `版本列表已过期，正在后台更新`), nil
}

// storeAppTagRefreshNow 同步取数并写快照，返回可直接展示的结果。
// 落库失败也要能返回数据：此时退化为「按实时结果返回、提示无法缓存」。
func storeAppTagRefreshNow(app *storedata.App, spec *StoreAppSpec, installType string) *StoreRepoTagsResult {
	result, fetchErr := storeAppVersionTags(app, spec, installType)
	if saved := storeAppTagSnapshotSave(app, installType, result, fetchErr); saved != nil {
		if fetchErr != nil {
			// 失败但保留了旧列表时，把这次失败原因带上，用户可点刷新重试
			return storeAppTagSnapshotWarn(storeAppTagSnapshotView(saved), storeAppTagFetchReason(fetchErr, result))
		}
		return storeAppTagSnapshotView(saved)
	}
	if fetchErr != nil || result == nil {
		_, platform := storeAppTagsSupported(app)
		return &StoreRepoTagsResult{
			RepoURL:  storeAppRepoURL(app),
			Platform: platform,
			Tags:     []StoreRepoTag{},
			Warning:  storeAppTagFetchReason(fetchErr, result),
		}
	}
	return limitStoreRepoTags(result)
}

// refreshAppTagAsync 后台刷新过期快照（同一应用同时只跑一轮）。
// 刷新失败不影响本次返回：旧列表继续可用，快照里的 warning 会在下次展示。
func (s *StoreService) refreshAppTagAsync(app *storedata.App, installType string) {
	key := storeAppTagCacheKey(app, installType)
	if strings.Compare(key, ``) == 0 {
		return
	}
	if _, loaded := storeAppTagRefreshing.LoadOrStore(key, true); loaded {
		return
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil || spec == nil {
		storeAppTagRefreshing.Delete(key)
		return
	}
	go func() {
		defer storeAppTagRefreshing.Delete(key)
		defer func() { _ = recover() }()
		clearStoreAppTagCache(app, installType)
		_ = storeAppTagSyncOne(app, installType)
	}()
}
