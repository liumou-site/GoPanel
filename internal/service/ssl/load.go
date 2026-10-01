// load.go 证书元信息的读取入口：统一把「未找到」翻译为服务层哨兵错误。
package ssl

import (
	"errors"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
)

// loadByID 按主键读取证书
func loadByID(id uint) (*certificatedata.Certificate, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{ID: &id})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return m, nil
}
