// sources.go 解析记录数据源聚合：dns-go 联动 + 云平台 DNS 账号。
//
// 候选源逐一真实探测（dns-go 调列记录接口、云账号并发做只读凭据校验），
// 结果带 OK 标志与异常原因返回；前端只把 OK 的源列为可查询选项。
package dnslink

import (
	"context"
	"sync"
	"time"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	dnslinkdata "cnb.cool/liumou178/GoPanel/internal/model/dnslink"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// sourceProbeTimeout 单个数据源探测超时（云厂商 API 波动时不拖垮整页）
const sourceProbeTimeout = 15 * time.Second

// Sources 聚合全部候选数据源及其状态。
// accounts 为 DNS 账号服务（nil 时跳过账号源，仅探测 dns-go）。
func Sources(ctx context.Context, accounts *dnsaccountsvc.Service) []dnslinkdata.RecordSource {
	ctx, cancel := context.WithTimeout(ctx, sourceProbeTimeout)
	defer cancel()

	out := []dnslinkdata.RecordSource{dnsgoSource()}
	if accounts == nil {
		return out
	}
	// 候选账号：仅 enabled=on（Resolve 也强制校验，此处先过滤减少无效探测）
	on := enum.On
	list, _, err := accounts.List(&dnsaccountdata.QueryRequest{Enabled: &on, Size: 100})
	if err != nil {
		logger.Warn(`读取 DNS 账号列表失败，数据源仅含 dns-go`, zap.Error(err))
		return out
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, acc := range list {
		if acc == nil {
			continue
		}
		wg.Add(1)
		go func(acc *dnsaccountsvc.View) {
			defer wg.Done()
			item := dnslinkdata.RecordSource{
				Kind: `account`, ID: acc.Uuid, Name: acc.Name,
				Provider: acc.Provider, OK: true,
			}
			res, err := accounts.Test(ctx, &dnsaccountsvc.TestInput{Uuid: acc.Uuid})
			switch {
			case err != nil:
				item.OK, item.Message = false, err.Error()
			case !res.OK:
				item.OK, item.Message = false, res.Message
			}
			mu.Lock()
			out = append(out, item)
			mu.Unlock()
		}(acc)
	}
	wg.Wait()
	return out
}

// dnsgoSource dns-go 数据源探测
func dnsgoSource() dnslinkdata.RecordSource {
	item := dnslinkdata.RecordSource{Kind: `dnsgo`, ID: `dnsgo`, Name: `dns-go`, OK: true}
	svc := New()
	if err := svc.Ping(); err != nil {
		item.OK, item.Message = false, err.Error()
	}
	return item
}
