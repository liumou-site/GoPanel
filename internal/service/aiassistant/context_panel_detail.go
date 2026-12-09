package aiassistant

import (
	"fmt"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	certificaterepo "cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	dnsaccountrepo "cnb.cool/liumou178/GoPanel/internal/repository/dnsaccount"
	hostnoderepo "cnb.cool/liumou178/GoPanel/internal/repository/hostnode"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

const (
	// panelDetailLimit 每类异常最多列出的条数（避免概览被长清单撑爆）。
	panelDetailLimit = 5
	// panelCertAlertDays 证书到期预警窗口（天）。
	panelCertAlertDays = 7
)

// panelDetailLines 需关注的异常明细：每类最多 5 条，让助手能直接点名具体对象，
// 而不是只知道「有 3 张证书过期」却不知道是哪 3 张。
func panelDetailLines() []string {
	lines := make([]string, 0, 10)
	lines = append(lines, certAlertLines()...)
	lines = append(lines, backendNodeAlertLines()...)
	lines = append(lines, hostNodeAlertLines()...)
	lines = append(lines, dnsAccountAlertLines()...)
	lines = append(lines, containerAlertLines()...)
	return lines
}

// certAlertLines 已过期或即将到期的证书（7 天内）。
func certAlertLines() []string {
	rows, err := certificaterepo.New().ListExpiring(panelCertAlertDays, panelDetailLimit)
	if err != nil {
		logger.Warn(`AI 概览读取证书到期信息失败`, zap.Error(err))
		return nil
	}
	if len(rows) == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(`需关注 · 证书到期（%d 天内或已过期）：`, panelCertAlertDays)}
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf(`- %s（域名：%s，%s）`,
			row.Name, row.Domains, certExpiryText(row.NotAfter)))
	}
	return lines
}

// backendNodeAlertLines 离线（或状态未知）的后端节点。
func backendNodeAlertLines() []string {
	offline := `off`
	rows, total, err := upstreamrepo.NewNode().List(&upstreamdata.NodeQueryRequest{
		Online: &offline, Page: 1, Size: panelDetailLimit,
	})
	if err != nil {
		logger.Warn(`AI 概览读取后端节点状态失败`, zap.Error(err))
		return nil
	}
	if total == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(`需关注 · 后端节点离线：共 %d 个`, total)}
	for _, node := range rows {
		address := node.Address
		if node.Port > 0 {
			address = fmt.Sprintf(`%s:%d`, node.Address, node.Port)
		}
		status := `启用`
		if strings.Compare(node.Status, ``) != 0 && strings.Compare(node.Status, `enabled`) != 0 {
			status = `已禁用`
		}
		lines = append(lines, fmt.Sprintf(`- %s（%s，%s，最近检测 %s）`,
			node.Name, address, status, agoText(node.LastCheckAt)))
	}
	return lines
}

// hostNodeAlertLines 非在线的受管主机节点（离线与状态未知都会导致该机器的数据不可采）。
func hostNodeAlertLines() []string {
	rows, _, err := hostnoderepo.New().List(nil)
	if err != nil {
		logger.Warn(`AI 概览读取受管主机节点失败`, zap.Error(err))
		return nil
	}
	lines := []string{}
	total := 0
	for _, node := range rows {
		if strings.Compare(node.Status, hostnodedata.StatusOnline) == 0 {
			continue
		}
		total++
		if len(lines) < panelDetailLimit {
			lines = append(lines, fmt.Sprintf(`- %s（%s，%s，最近检测 %s）`,
				node.Name, node.Address, hostNodeStatusName(node.Status), agoText(node.LastCheckAt)))
		}
	}
	if total == 0 {
		return nil
	}
	head := fmt.Sprintf(`需关注 · 受管主机节点非在线：共 %d 个`, total)
	return append([]string{head}, lines...)
}

// dnsAccountAlertLines 连接检测失败的 DNS 账号（ACME 签发失败的高频根因）。
func dnsAccountAlertLines() []string {
	fail := dnsaccountdata.ConnStatusFail
	rows, total, err := dnsaccountrepo.New().List(&dnsaccountdata.QueryRequest{
		ConnStatus: &fail, Page: 1, Size: panelDetailLimit,
	})
	if err != nil {
		logger.Warn(`AI 概览读取 DNS 账号状态失败`, zap.Error(err))
		return nil
	}
	if total == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(`需关注 · DNS 账号连接失败：共 %d 个`, total)}
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf(`- %s（厂商 %s，%s）`,
			row.Name, row.Provider, truncate(row.ConnMessage, 80)))
	}
	return lines
}

// containerAlertLines 未处于运行状态的容器（Docker 不可用时静默跳过）。
func containerAlertLines() []string {
	items, err := containersvc.Svc.ListContainers(``, true, ``)
	if err != nil {
		logger.Debug(`AI 概览跳过容器明细（Docker 不可用）`, zap.Error(err))
		return nil
	}
	lines := []string{}
	total := 0
	for _, item := range items {
		if strings.Compare(item.State, `running`) == 0 {
			continue
		}
		total++
		if len(lines) < panelDetailLimit {
			lines = append(lines, fmt.Sprintf(`- %s（镜像 %s，状态 %s）`, item.Name, item.Image, item.Status))
		}
	}
	if total == 0 {
		return nil
	}
	head := fmt.Sprintf(`需关注 · 容器未运行：共 %d 个`, total)
	return append([]string{head}, lines...)
}

// certExpiryText 用到期时间戳渲染「已过期 N 天 / N 天后到期」。
func certExpiryText(notAfter uint) string {
	if notAfter == 0 {
		return `未设置到期时间`
	}
	remaining := util.ToInt64(notAfter) - time.Now().Unix()
	if remaining <= 0 {
		days := -remaining / 86400
		if days == 0 {
			return `已过期（不足 1 天）`
		}
		return fmt.Sprintf(`已过期 %d 天`, days)
	}
	days := remaining / 86400
	if days == 0 {
		return `今天内到期`
	}
	return fmt.Sprintf(`%d 天后到期`, days)
}

// agoText 把 Unix 秒渲染成「N 分钟前」这类相对时间。
func agoText(unix uint) string {
	if unix == 0 {
		return `从未检测`
	}
	seconds := time.Now().Unix() - util.ToInt64(unix)
	switch {
	case seconds < 60:
		return `刚刚`
	case seconds < 3600:
		return fmt.Sprintf(`%d 分钟前`, seconds/60)
	case seconds < 86400:
		return fmt.Sprintf(`%d 小时前`, seconds/3600)
	default:
		return fmt.Sprintf(`%d 天前`, seconds/86400)
	}
}

// hostNodeStatusName 主机节点状态展示名。
func hostNodeStatusName(status string) string {
	switch status {
	case hostnodedata.StatusOnline:
		return `在线`
	case hostnodedata.StatusOffline:
		return `离线`
	default:
		return `状态未知`
	}
}
