// Package statistics 安装统计端的业务层。
//
// 两个职责：
//   - 接收主程序的上报并按安装 ID 幂等聚合（ingest.go）；
//   - 为公共统计页与应用商店排序提供只读聚合结果（query.go）。
//
// 统计端**没有管理员账号**：没有登录态、没有写业务数据的后台接口，
// 对外只有「上报」与「公共查询」两组接口，因此本包不引入任何鉴权依赖。
package statistics

import (
	"errors"

	statrepo "cnb.cool/liumou178/GoPanel/internal/repository/statistics"
)

// ErrInstallIDRequired 上报缺少安装 ID（统计端无法幂等，只能拒收）。
var ErrInstallIDRequired = errors.New(`缺少安装 ID（install_id）`)

// Service 统计端业务服务。
type Service struct {
	repo  *statrepo.Repo // 统计仓储
	repos []RepoSpec     // 需要采集收藏 / Fork 的代码托管平台仓库
}

// New 创建统计端业务服务（仓库取官方默认配置）。
func New() *Service {
	return NewWithRepos(``, ``)
}
