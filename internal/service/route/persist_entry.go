// persist_entry.go 配置行的拼装（写入行与删除行必须同构，才能精确命中）。
package route

import (
	"strings"

	routedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/route"
)

// routeEntry 静态路由在配置文件中的单行形态（networkd 的 [Route] 段字段）。
func routeEntry(req *routedata.CreateRequest) string {
	parts := []string{`Destination=` + req.Destination}
	if req.Gateway != `` {
		parts = append(parts, `Gateway=`+req.Gateway)
	}
	if req.Device != `` {
		parts = append(parts, `GatewayOnLink=`+boolYesNo(req.Gateway != `` && req.OnLink))
	}
	if req.Metric > 0 {
		parts = append(parts, `Metric=`+itoa(req.Metric))
	}
	return strings.Join(parts, ` `)
}

// deleteRouteEntry 删除时的匹配行（与写入行同构，保证精确命中）。
func deleteRouteEntry(req *routedata.DeleteRequest) string {
	parts := []string{`Destination=` + req.Destination}
	if req.Gateway != `` {
		parts = append(parts, `Gateway=`+req.Gateway)
	}
	return strings.Join(parts, ` `)
}

// policyEntry 策略路由在配置文件中的单行形态。
func policyEntry(req *routedata.PolicyCreateRequest) string {
	parts := []string{`Rule=` + itoa(req.Priority)}
	if req.From != `` && req.From != `all` {
		parts = append(parts, `from `+req.From)
	}
	if req.To != `` && req.To != `all` {
		parts = append(parts, `to `+req.To)
	}
	if req.FwMark != `` {
		parts = append(parts, `fwmark `+req.FwMark)
	}
	parts = append(parts, `lookup `+req.Table)
	return strings.Join(parts, ` `)
}

// deletePolicyEntry 删除时的匹配行。
func deletePolicyEntry(req *routedata.PolicyDeleteRequest) string {
	parts := []string{`Rule=` + itoa(req.Priority)}
	if req.From != `` && req.From != `all` {
		parts = append(parts, `from `+req.From)
	}
	if req.To != `` && req.To != `all` {
		parts = append(parts, `to `+req.To)
	}
	if req.FwMark != `` {
		parts = append(parts, `fwmark `+req.FwMark)
	}
	if req.Table != `` {
		parts = append(parts, `lookup `+req.Table)
	}
	return strings.Join(parts, ` `)
}

// boolYesNo 布尔转 networkd 的 yes/no。
func boolYesNo(v bool) string {
	if v {
		return `yes`
	}
	return `no`
}
