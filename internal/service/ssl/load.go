// load.go 证书元信息的读取入口：统一把「未找到」翻译为服务层哨兵错误。
package ssl

import (
	"errors"

	certificatedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/certificate"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
)

// loadByUuid 按全局标识读取证书
func loadByUuid(uuid string) (*certificatedata.Certificate, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return m, nil
}
