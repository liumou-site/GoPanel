// acme_task.go 云平台（ACME）签发与续期的后台任务化。
//
// 为什么必须后台化：DNS-01 要等 DNS 生效（脚本内最长等待约 30s，整体超时 5 分钟），
// 同步挂在 HTTP 请求里必然被前端超时打断——而 CA 那边可能已经把证书签出来了，
// 用户看到「失败」但证书其实已签发，重试又撞上 CA 速率限制。
//
// 改为任务中心后：
//   - POST 立即返回 task_id，请求本身不再有超时问题；
//   - 前端轮询任务详情即可看到步骤、进度与实时日志（含 ACME 各阶段回显）；
//   - 关掉页面也能在「任务中心」继续查看（进度状态落库，不依赖前端会话）；
//   - 终态自动推送站内通知（任务中心统一处理），成功通知带上证书有效期摘要。
package ssl

import (
	"context"
	"fmt"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// acmeTaskContext 单次签发/续期任务在步骤间共享的数据（闭包持有，步骤串行无竞态）
type acmeTaskContext struct {
	model  *certificatedata.Certificate // 证书实体（新签时为未落库的新对象）
	env    *acmeIssueEnv                // 准备阶段产出的执行环境
	keyPEM string                       // 申请阶段得到的证书私钥 PEM
	isNew  bool                         // true=新签（落库新增），false=续期（落库更新）
}

// notAfterText 证书到期日文本（用于任务日志与成功摘要）
func notAfterText(m *certificatedata.Certificate) string {
	if m == nil || m.NotAfter == 0 {
		return `未知`
	}
	return time.Unix(util.ToInt64(m.NotAfter), 0).Format(`2006-01-02`)
}

// IssueACMETask 创建 ACME 签发任务并立即返回任务 ID。
//
// 廉价且必然失败的入参校验（名称/域名/DNS 账号/重名）在创建任务前同步完成：
// 这类错误直接返回给用户改，不必先建一个注定失败的任务。
func (s *Service) IssueACMETask(in *ACMEInput) (string, error) {
	m, err := s.prepareACMEIssue(in)
	if err != nil {
		return ``, err
	}
	tc := &acmeTaskContext{model: m, isNew: true}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:    taskdata.TypeCertificate,
		Operate: taskdata.OperateIssue,
		Name:    fmt.Sprintf(`签发证书 [%s]`, strings.Join(m.DomainList(), `, `)),
	}, s.acmeTaskSteps(tc)...)
}

// RenewACMETask 创建 ACME 续期任务并立即返回任务 ID。
//
// ResourceUuid 用证书 UUID：同一证书已有运行中的续期任务时直接返回 ErrTaskRunning（防重入）。
func (s *Service) RenewACMETask(uuid string, domains []string) (string, error) {
	m, err := s.prepareACMERenew(uuid, domains)
	if err != nil {
		return ``, err
	}
	tc := &acmeTaskContext{model: m, isNew: false}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeCertificate,
		Operate:      taskdata.OperateRenew,
		Name:         fmt.Sprintf(`续期证书 [%s]`, strings.Join(m.DomainList(), `, `)),
		ResourceUuid: m.Uuid,
	}, s.acmeTaskSteps(tc)...)
}

// acmeTaskSteps 签发与续期共用的三步（进度按步骤数折算，细节写进步骤日志）
func (s *Service) acmeTaskSteps(tc *acmeTaskContext) []tasksvc.Step {
	persistName := `写入证书与私钥`
	if !tc.isNew {
		persistName = `更新证书与私钥`
	}
	return []tasksvc.Step{
		{Name: `准备签发环境`, Fn: s.taskStepACMEPrepare(tc)},
		{Name: `DNS-01 验证并申请证书`, Fn: s.taskStepACMEObtain(tc)},
		{Name: persistName, Fn: s.taskStepACMEPersist(tc)},
	}
}

// taskStepACMEPrepare 解析 CA 目录地址、DNS 凭据并构建 ACME 客户端
func (s *Service) taskStepACMEPrepare(tc *acmeTaskContext) tasksvc.StepFunc {
	return func(_ context.Context, r *tasksvc.Runner) error {
		domains := strings.Join(tc.model.DomainList(), `, `)
		r.Logf(`证书名称：%s`, tc.model.Name)
		r.Logf(`覆盖域名：%s`, domains)
		env, err := s.prepareACMEEnv(tc.model)
		if err != nil {
			return err
		}
		tc.env = env
		r.Logf(`CA 目录地址：%s`, env.directory)
		r.Logf(`DNS 账号凭据已就绪（DNS-01 验证）`)
		return nil
	}
}

// taskStepACMEObtain 执行 ACME 申请：DNS 记录写入、等待生效、下载证书
func (s *Service) taskStepACMEObtain(tc *acmeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if tc.env == nil {
			return fmt.Errorf(`签发环境未就绪`)
		}
		keyPEM, err := s.obtainACME(ctx, tc.model, tc.env, func(message string) {
			r.Logf(`%s`, message)
		})
		if err != nil {
			return err
		}
		tc.keyPEM = keyPEM
		return nil
	}
}

// taskStepACMEPersist 落库证书并写入私钥文件（新签新增 / 续期更新）
func (s *Service) taskStepACMEPersist(tc *acmeTaskContext) tasksvc.StepFunc {
	return func(_ context.Context, r *tasksvc.Runner) error {
		if strings.Compare(tc.keyPEM, ``) == 0 {
			return fmt.Errorf(`未取到证书私钥`)
		}
		if tc.isNew {
			if err := certificateRepo.Create(tc.model); err != nil {
				return err
			}
			// 私钥以证书 Id 命名落盘，须在拿到主键后写入（数据库不存私钥）
			setCertificateKey(tc.model, tc.keyPEM)
		} else {
			setCertificateKey(tc.model, tc.keyPEM)
			if err := certificateRepo.Update(tc.model); err != nil {
				return err
			}
			// 续期成功后重载绑定该证书的站点，让新证书立即生效
			reloaded, failures := s.reloadBoundSites(tc.model)
			refreshPanelTLS(tc.model)
			if reloaded > 0 {
				r.Logf(`绑定该证书的站点已自动重载 %d 个，新证书立即生效`, reloaded)
			}
			for _, f := range failures {
				r.Logf(`站点重载失败：%s`, f)
			}
		}
		// 成功摘要会进站内通知：带上域名、签发者与到期时间，比「全部步骤执行成功」有用
		r.SetResult(`证书 %s 已生效，签发者 %s，有效期至 %s`,
			strings.Join(tc.model.DomainList(), `, `), tc.model.Issuer, notAfterText(tc.model))
		r.Logf(`已写入证书与私钥（到期 %s）`, notAfterText(tc.model))
		return nil
	}
}
