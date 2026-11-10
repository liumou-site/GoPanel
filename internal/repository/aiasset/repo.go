// Package aiasset AI 平台资产仓储：平台、账户与状态三张表的数据访问。
package aiasset

import (
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 资产数据访问（DB 经 store.GetDB 获取，与其余域一致）。
type Repo struct{}

// New 创建资产仓储。
func New() *Repo { return &Repo{} }

func now() uint { return util.ToUint(time.Now().Unix()) }
