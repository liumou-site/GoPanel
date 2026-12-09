// connect.go DNS 账号连接状态：单个/全部账号检测与状态落库。
//
// 与 test.go 的区别：test.go 面向「配置页试一下凭据」，可以测未保存的表单值；
// 本文件面向「已保存账号的连接状态」——检测结果回写 conn_status / conn_checked，
// 列表直接展示，后台定时检测也复用同一条路径。
package dnsaccount

import (
	"context"
	"strings"
	"sync"
	"time"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// connCheckTimeout 单个账号连接检测超时
const connCheckTimeout = 30 * time.Second

// CheckResult 单个账号的连接检测结果（已落库后的视图）
type CheckResult struct {
	Uuid      string `json:"uuid"`       // 账号 UUID
	Name      string `json:"name"`       // 账号名称
	Provider  string `json:"provider"`   // DNS 厂商标识
	OK        bool   `json:"ok"`         // 是否连通
	Message   string `json:"message"`    // 结果描述（失败时为厂商错误摘要）
	LatencyMs int64  `json:"latency_ms"` // 探测耗时（毫秒）
	Checked   uint   `json:"checked"`    // 检测时间（Unix 秒）
}

// BatchResult 批量检测结果
type BatchResult struct {
	Total     int            `json:"total"`      // 参与检测的账号数
	OK        int            `json:"ok"`         // 连通数
	Fail      int            `json:"fail"`       // 失败数
	CheckedAt uint           `json:"checked_at"` // 本轮检测完成时间（Unix 秒）
	Items     []*CheckResult `json:"items"`      // 各账号检测明细
}

// CheckOne 检测单个账号并把结果回写状态字段。
//
// 账号不存在返回 ErrNotFound；停用账号按失败记录（不发起网络请求）。
// 检测本身失败不算接口错误：结果随 200 返回，OK=false 表示连接异常。
func (s *Service) CheckOne(ctx context.Context, uuid string) (*CheckResult, error) {
	m, err := s.load(uuid)
	if err != nil {
		return nil, err
	}
	res := s.checkAccount(ctx, m)
	if err := s.saveCheckResult(res); err != nil {
		return nil, err
	}
	return res, nil
}

// CheckAll 检测全部账号（含停用账号；逐个检测，单个失败不影响其它）。
//
// 前端「全部检测」走这条串行路径，避免瞬时打满厂商 API；
// 后台定时检测走 CheckAllConcurrent（并发），两者共用同一份探测与回写逻辑。
func (s *Service) CheckAll(ctx context.Context) (*BatchResult, error) {
	rows, err := dnsaccountRepo.ListAll()
	if err != nil {
		return nil, err
	}
	results := make([]*CheckResult, 0, len(rows))
	for _, m := range rows {
		results = append(results, s.checkAccount(ctx, m))
	}
	return s.collect(results), nil
}

// CheckAllConcurrent 并发检测全部账号（后台定时检测用，避免逐个串行拖长周期）。
func (s *Service) CheckAllConcurrent(ctx context.Context) (*BatchResult, error) {
	rows, err := dnsaccountRepo.ListAll()
	if err != nil {
		return nil, err
	}
	results := make([]*CheckResult, len(rows))
	var wg sync.WaitGroup
	for i, m := range rows {
		wg.Add(1)
		go func(idx int, m *dnsaccountdata.Account) {
			defer wg.Done()
			results[idx] = s.checkAccount(ctx, m)
		}(i, m)
	}
	wg.Wait()
	return s.collect(results), nil
}

// collect 汇总一轮检测结果并逐个回写状态（回写失败只记日志，不中断本轮）。
func (s *Service) collect(results []*CheckResult) *BatchResult {
	out := &BatchResult{Total: len(results), Items: make([]*CheckResult, 0, len(results))}
	for _, res := range results {
		if res == nil {
			continue
		}
		if err := s.saveCheckResult(res); err != nil {
			logger.Warn(`DNS 账号连接状态回写失败`,
				zap.String(`uuid`, res.Uuid), zap.Error(err))
		}
		if res.OK {
			out.OK++
		} else {
			out.Fail++
		}
		out.Items = append(out.Items, res)
	}
	out.CheckedAt = util.ToUint(time.Now().Unix())
	logger.Info(`DNS 账号连接检测完成`,
		zap.Int(`total`, out.Total), zap.Int(`ok`, out.OK), zap.Int(`fail`, out.Fail))
	return out
}

// checkAccount 执行一次只读连通性探测，不回写（便于测试与并发复用）。
func (s *Service) checkAccount(ctx context.Context, m *dnsaccountdata.Account) *CheckResult {
	res := &CheckResult{
		Uuid:     m.Uuid,
		Name:     m.Name,
		Provider: m.Provider,
		Message:  `连接成功`,
		Checked:  util.ToUint(time.Now().Unix()),
	}
	if strings.Compare(m.Enabled, `on`) != 0 {
		res.Message = `账号已停用，未发起检测`
		return res
	}
	cred, err := s.Resolve(m.Uuid)
	if err != nil {
		res.Message = err.Error()
		return res
	}
	if credentialVerifier == nil {
		res.Message = `连接检测功能未装配，请重启面板后重试`
		return res
	}
	checkCtx, cancel := context.WithTimeout(ctx, connCheckTimeout)
	defer cancel()
	start := time.Now()
	verifyErr := credentialVerifier(checkCtx, cred)
	res.LatencyMs = time.Since(start).Milliseconds()
	if verifyErr != nil {
		res.Message = verifyErr.Error()
		return res
	}
	res.OK = true
	return res
}

// saveCheckResult 回写连接状态（状态、描述、耗时、检测时间）
func (s *Service) saveCheckResult(res *CheckResult) error {
	if res == nil {
		return ErrNotFound
	}
	status := dnsaccountdata.ConnStatusFail
	if res.OK {
		status = dnsaccountdata.ConnStatusOK
	}
	return dnsaccountRepo.UpdateConnStatus(&dnsaccountdata.ConnStatusParams{
		Uuid:    res.Uuid,
		Status:  status,
		Message: truncateMessage(res.Message),
		Latency: res.LatencyMs,
		Checked: res.Checked,
	})
}

// truncateMessage 截断超长错误描述（列宽 500）
func truncateMessage(msg string) string {
	const max = 480
	if len(msg) <= max {
		return msg
	}
	return msg[:max] + `...`
}
