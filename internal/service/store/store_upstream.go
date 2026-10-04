// store_upstream.go 商店应用端口 → 上游资产的自动创建与应用关联。
//
// 安装向导勾选「添加到上游」的端口，在安装成功后自动创建上游资产
// （负载均衡组，后端指向 127.0.0.1:宿主机端口）并写入来源应用标识
// （upstream.app_ident）：反向代理绑定该上游即把域名流量转发到应用后端。
// 幂等：同名上游已存在（重装 / 重复安装）跳过；失败仅记日志不影响安装。
package service

import (
	"fmt"
	"strconv"
	"strings"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	upstreamsvc "cnb.cool/liumou.site/GoPanel/internal/service/upstream"

	"go.uber.org/zap"
)

// ensureAppUpstreams 为勾选「添加到上游」的端口创建上游资产（幂等）。
// 端口经 .env 变量表插值（与防火墙放行同一求值口径）；HTTP/HTTPS 类型的
// 端口才创建（四层 tcp/udp 端口对 HTTP 上游无意义）。
func (s *StoreService) ensureAppUpstreams(ident string, ports []StoreApplyPort, vars map[string]string) {
	for _, item := range ports {
		if !item.CreateUpstream {
			continue
		}
		hostPort := strings.TrimSpace(RenderStoreTemplate(strings.TrimSpace(item.Host), vars))
		port, err := strconv.Atoi(hostPort)
		if err != nil || port < 1 || port > 65535 {
			logger.Warn(`商店应用端口创建上游跳过：端口无效`,
				zap.String(`ident`, ident), zap.String(`host`, item.Host))
			continue
		}
		name := fmt.Sprintf(`%s-%s`, ident, hostPort)
		svc := upstreamsvc.New()
		exists, err := svc.CountByName(name)
		if err != nil {
			logger.Warn(`商店应用端口创建上游失败（查询冲突）`,
				zap.String(`ident`, ident), zap.String(`name`, name), zap.Error(err))
			continue
		}
		if exists {
			continue
		}
		_, err = svc.Create(&upstreamdata.SaveInput{
			Name:     name,
			Protocol: `http`,
			Remark:   `商店应用自动创建（端口 ` + hostPort + `）`,
			AppIdent: ident,
			Nodes: []upstreamdata.Node{{
				Name:    name,
				Address: `127.0.0.1`,
				Port:    port,
			}},
		})
		if err != nil {
			logger.Warn(`商店应用端口创建上游失败`,
				zap.String(`ident`, ident), zap.String(`name`, name), zap.Error(err))
			continue
		}
		logger.Info(`商店应用端口已自动创建上游资产`,
			zap.String(`ident`, ident), zap.String(`name`, name), zap.Int(`port`, port))
	}
}
