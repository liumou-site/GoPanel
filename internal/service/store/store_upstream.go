// store_upstream.go 商店应用端口 → 后端节点资源与上游资产的自动创建与应用关联。
//
// 上游与后端节点是两个独立资产，安装端口行分别有「创建上游」与「创建后端
// 节点」开关；两者都不勾选时跳过。创建后端节点即登记 127.0.0.1:宿主机端口
// （app_ident 标记来源应用）；创建上游则创建同名资产并绑定该节点（权重 1）。
// 只勾「创建上游」时优先复用已有节点，没有才补建（兼容旧版单开关请求）。
//
// 反向代理绑定该上游即把域名流量转发到应用后端；节点作为全局资源可被
// 其它上游复用（同一应用后端接入多个负载均衡组）。
//
// 幂等：同名节点 / 上游已存在（重装、重复安装）直接复用或跳过；
// 失败仅记日志不影响安装结果。全链路输出任务日志行，便于在任务中心
// 追溯「为什么没建出来」。
package service

import (
	"fmt"
	"strconv"
	"strings"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	upstreamsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"

	"go.uber.org/zap"
)

// ensureAppUpstreams 按端口行的两个开关分别创建后端节点与上游资产（幂等）。
// 端口经 .env 变量表插值（与防火墙放行同一求值口径）。
// 返回任务日志行（每端口一行结果），供任务中心展示与排查。
func (s *StoreService) ensureAppUpstreams(ident string, ports []StoreApplyPort, vars map[string]string) []string {
	svc := upstreamsvc.New()
	logs := make([]string, 0, len(ports))
	for _, item := range ports {
		if !item.CreateUpstream && !item.CreateBackendNode {
			continue
		}
		hostPort := strings.TrimSpace(RenderStoreTemplate(strings.TrimSpace(item.Host), vars))
		port, err := strconv.Atoi(hostPort)
		if err != nil || port < 1 || port > 65535 {
			line := fmt.Sprintf(`跳过创建节点与上游：端口无效（原始值 %s）`, item.Host)
			logs = append(logs, line)
			logger.Warn(`商店应用端口创建上游跳过：端口无效`,
				zap.String(`ident`, ident), zap.String(`host`, item.Host))
			continue
		}
		name := fmt.Sprintf(`%s-%s`, ident, hostPort)
		params := &upstreamdata.EnsureNodeParams{
			Name: name, Address: `127.0.0.1`, Port: port, AppIdent: ident,
			Remark: `商店应用自动创建（端口 ` + hostPort + `）`, Status: `enabled`,
		}
		// 上游与后端节点是两个独立资产：分别按各自的开关决定创建与否。
		// 只建上游时先复用已有节点；没有节点则补建（兼容旧请求：一个开关同时建两者）。
		var nodeUuid string
		var nodeCreated bool
		if item.CreateBackendNode {
			nodeUuid, nodeCreated, err = svc.EnsureNode(params)
		} else {
			nodeUuid, err = svc.FindNode(name, params.Address, port)
			if err == nil && nodeUuid == `` {
				nodeUuid, nodeCreated, err = svc.EnsureNode(params)
				if err == nil {
					logs = append(logs, fmt.Sprintf(`上游依赖的后端节点 %s 不存在，已自动补建`, name))
				}
			}
		}
		if err != nil {
			line := fmt.Sprintf(`后端节点 %s 创建失败：%v`, name, err)
			logs = append(logs, line)
			logger.Warn(`商店应用端口创建后端节点失败`,
				zap.String(`ident`, ident), zap.String(`name`, name), zap.Error(err))
			continue
		}
		if nodeCreated && item.CreateBackendNode {
			logs = append(logs, fmt.Sprintf(`已创建后端节点 %s（127.0.0.1:%s，来源应用 %s），在线状态检测已在后台启动`, name, hostPort, ident))
		} else if !nodeCreated && nodeUuid != `` {
			logs = append(logs, fmt.Sprintf(`后端节点 %s 已存在，直接复用`, name))
		}
		if !item.CreateUpstream {
			continue
		}
		exists, err := svc.CountByName(name)
		if err != nil {
			line := fmt.Sprintf(`上游 %s 冲突查询失败：%v`, name, err)
			logs = append(logs, line)
			logger.Warn(`商店应用端口创建上游失败（查询冲突）`,
				zap.String(`ident`, ident), zap.String(`name`, name), zap.Error(err))
			continue
		}
		if exists {
			logs = append(logs, fmt.Sprintf(`上游 %s 已存在，跳过创建`, name))
			continue
		}
		_, err = svc.Create(&upstreamdata.SaveInput{
			Name:     name,
			Protocol: `http`,
			Remark:   `商店应用自动创建（端口 ` + hostPort + `）`,
			AppIdent: ident,
			Bindings: []upstreamdata.NodeBindInput{{
				NodeUuid: nodeUuid,
				Weight:   1,
			}},
		})
		if err != nil {
			line := fmt.Sprintf(`上游 %s 创建失败：%v`, name, err)
			logs = append(logs, line)
			logger.Warn(`商店应用端口创建上游失败`,
				zap.String(`ident`, ident), zap.String(`name`, name), zap.Error(err))
			continue
		}
		logs = append(logs, fmt.Sprintf(`已创建上游 %s 并绑定后端节点（127.0.0.1:%s），反向代理可直接绑定该上游`, name, hostPort))
		logger.Info(`商店应用端口已自动创建节点与上游资产`,
			zap.String(`ident`, ident), zap.String(`name`, name), zap.Int(`port`, port), zap.String(`node_uuid`, nodeUuid))
	}
	return logs
}
