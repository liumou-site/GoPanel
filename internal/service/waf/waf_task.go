// waf_task.go WAF 引擎安装与 CRS 规则集安装的后台任务化。
//
// 为什么任务化：引擎安装要在宿主机上下载 coraza-nginx、编译 nginx 动态模块
// （脚本超时 600 秒），CRS 安装要下载规则集发布包——网络慢时都是分钟级操作，
// 同步 HTTP 请求没有进度可看，也容易被前端超时打断。改为后台任务后立即返回
// 任务 ID，脚本输出实时写入任务日志。
//
// 注意：底层脚本 / curl 不支持上下文取消，因此不开放强制终止；
// 引擎与 CRS 各自固定资源键防重入（同时只允许一个安装任务）。
package waf

import (
	"context"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// InstallEngineTask 创建「安装 WAF 引擎」后台任务，立即返回任务 ID。
func (s *Service) InstallEngineTask() (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeWaf,
		Operate:      taskdata.OperateWafEngineInstall,
		Name:         `安装 WAF 引擎（coraza-nginx）`,
		ResourceUuid: `waf-engine-install`,
	}, tasksvc.Step{Name: `下载并编译 coraza-nginx 模块`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		output, err := s.InstallEngine()
		if output != `` {
			r.Logf(`%s`, strings.TrimSpace(output))
		}
		if err != nil {
			return err
		}
		r.SetResult(`WAF 引擎安装完成，可在「WAF → 设置」确认引擎状态`)
		return nil
	}})
}

// InstallCrsTask 创建「安装 OWASP CRS 规则集」后台任务，立即返回任务 ID。
func (s *Service) InstallCrsTask() (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeWaf,
		Operate:      taskdata.OperateWafCrsInstall,
		Name:         `安装 OWASP CRS 规则集`,
		ResourceUuid: `waf-crs-install`,
	}, tasksvc.Step{Name: `下载并安装 CRS 规则集`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		message, err := s.InstallCrs()
		if message != `` {
			r.Logf(`%s`, strings.TrimSpace(message))
		}
		if err != nil {
			return err
		}
		r.SetResult(`OWASP CRS 规则集安装完成`)
		return nil
	}})
}
