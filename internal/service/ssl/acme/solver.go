// solver.go ACME DNS-01 挑战应答：把校验值写成云平台 DNS 的 TXT 记录。
//
// 为什么用 DNS-01：
//   - 不需要 CA 回连公网端口，内网 / 反代后的站点同样可签发；
//   - 支持通配符证书（客户端的 HTTP-01 不支持）；
//   - 凭据落在面板托管的云平台 DNS 账号上，签发链路不依赖面板所在网络直连 CA。
package acme

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/mholt/acmez/v3/acme"

	"go.uber.org/zap"
)

// dnsSolver 基于云平台 DNS 账号的 DNS-01 应答器
type dnsSolver struct {
	provider Provider // DNS 厂商适配器
	// progress 阶段进度回调（可选）：写入/清理 TXT 记录、等待生效时汇报，
	// 由后台任务写入任务日志
	progress func(message string)
	// created 记录本次已创建的 TXT 记录，供 CleanUp 清理
	mu      sync.Mutex        // 保护 created 的互斥锁
	created map[string]Record // 本次已创建的 TXT 记录（键为记录名）
}

// newDNSSolver 构建 DNS-01 应答器
func newDNSSolver(cred *Credentials, progress func(message string)) (*dnsSolver, error) {
	provider, err := NewProvider(cred)
	if err != nil {
		return nil, err
	}
	return &dnsSolver{
		provider: provider,
		progress: progress,
		created:  map[string]Record{},
	}, nil
}

// report 安全地报告一次阶段进度
func (s *dnsSolver) report(format string, args ...any) {
	if s.progress == nil {
		return
	}
	s.progress(fmt.Sprintf(format, args...))
}

// Present 写入 TXT 记录（记录名与校验值由 acmez 给出）
func (s *dnsSolver) Present(ctx context.Context, challenge acme.Challenge) error {
	name := strings.TrimSuffix(challenge.DNS01TXTRecordName(), `.`)
	value := challenge.DNS01KeyAuthorization()
	id, err := s.provider.CreateTXT(ctx, Record{Name: name, Value: value})
	if err != nil {
		return fmt.Errorf(`写入 DNS 记录 %s 失败: %w`, name, err)
	}
	s.mu.Lock()
	s.created[name] = Record{ID: id, Name: name, Value: value}
	s.mu.Unlock()
	s.report(`已写入 DNS TXT 记录：%s`, name)
	logger.Info(`ACME DNS-01 记录已写入`, zap.String(`name`, name))
	return nil
}

// Wait 等待记录传播后再通知 CA 校验
func (s *dnsSolver) Wait(ctx context.Context, _ acme.Challenge) error {
	s.report(`等待 DNS 记录生效（最多 %d 秒）`,
		int(challengeWaitInterval.Seconds())*challengeWaitAttempts)
	return waitForTXT(ctx, challengeWaitInterval, challengeWaitAttempts)
}

// CleanUp 删除本次写入的 TXT 记录（失败不影响签发结果，仅告警）
func (s *dnsSolver) CleanUp(ctx context.Context, challenge acme.Challenge) error {
	name := strings.TrimSuffix(challenge.DNS01TXTRecordName(), `.`)
	s.mu.Lock()
	record, ok := s.created[name]
	if ok {
		delete(s.created, name)
	}
	s.mu.Unlock()
	if !ok {
		return nil
	}
	// 清理使用独立上下文，避免主流程取消后残留记录
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := s.provider.DeleteTXT(cleanCtx, record); err != nil {
		logger.Warn(`清理 ACME DNS-01 记录失败`,
			zap.String(`name`, name), zap.String(`error`, err.Error()))
		return nil
	}
	s.report(`已清理 DNS TXT 记录：%s`, name)
	logger.Info(`ACME DNS-01 记录已清理`, zap.String(`name`, name))
	return nil
}

// 确保实现 acmez 的 Solver 与 Waiter 接口
var (
	_ interface {
		Present(context.Context, acme.Challenge) error
		CleanUp(context.Context, acme.Challenge) error
	} = (*dnsSolver)(nil)
	_ interface {
		Wait(context.Context, acme.Challenge) error
	} = (*dnsSolver)(nil)
)
