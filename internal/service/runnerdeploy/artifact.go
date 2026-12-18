// artifact.go 执行 runner-go 下发的二进制 / 原生包产物部署任务。
package runnerdeploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

func classifyJobError(err error) (string, string) {
	if errors.Is(err, context.Canceled) {
		return `cancelled`, `任务已取消`
	}
	return `failure`, err.Error()
}

func (s *Service) executeArtifactDeploy(ctx context.Context, j *job, reporter *jobReporter, result *jobResult) error {
	mode := strings.TrimSpace(j.DeployMode)
	label := `二进制`
	if strings.Compare(mode, `package`) == 0 {
		label = `原生包`
	}
	appIdent := strings.TrimSpace(j.DeployAppIdent)
	if len(appIdent) == 0 {
		return fmt.Errorf(`任务未携带部署端应用标识（deploy_app_ident）`)
	}
	downloadURL := strings.TrimSpace(j.DeployArtifactURL)
	if len(downloadURL) == 0 {
		return fmt.Errorf(`任务未携带部署产物下载地址（deploy_artifact_url）`)
	}
	version := strings.TrimSpace(j.DeployArtifactVer)
	reporter.log(ctx, `▶ 接收%s部署任务 #%d：%s（环境 %s）`, label, j.RunID, j.DeploymentName, j.DeployEnvironment)
	reporter.log(ctx, `应用 %s 目标版本 %s`, appIdent, fallbackText(version, `保持当前版本`))
	if strings.Compare(strings.TrimSpace(j.DeployArtifactName), ``) != 0 {
		reporter.log(ctx, `产物文件 %s（%d 字节）`, j.DeployArtifactName, j.DeployArtifactSize)
	}
	reporter.log(ctx, `下载产物：%s`, downloadURL)
	taskID, appName, err := storesvc.StoreSvc.UpgradeStoreFromArtifact(&storedata.StoreArtifactUpgradeParams{
		Ident: appIdent, Operator: `runner-go`, Version: version, ArtifactURL: downloadURL,
		ArtifactName: j.DeployArtifactName, SHA256: j.DeployArtifactSHA256,
	})
	if err != nil {
		return fmt.Errorf(`准备应用产物升级失败（%s）: %w`, appIdent, err)
	}
	reporter.log(ctx, `产物已下载并校验，已创建升级任务 %s：%s`, taskID, appName)
	if err := waitPanelTask(ctx, taskID); err != nil {
		return fmt.Errorf(`应用产物升级失败（%s）: %w`, appName, err)
	}
	result.UpdatedApps = append(result.UpdatedApps, appName)
	result.ArtifactResult = fmt.Sprintf(`%s产物升级 %s`, label, appName)
	reporter.log(ctx, `✔ 应用已通过%s产物更新：%s`, label, appName)
	if url := strings.TrimSpace(j.DeployHealthURL); len(url) != 0 {
		waitSec := j.DeployHealthWaitSec
		if waitSec <= 0 {
			waitSec = 60
		}
		if waitSec > 600 {
			waitSec = 600
		}
		reporter.log(ctx, `健康检查 %s（最多 %d 秒）...`, url, waitSec)
		if err := waitHTTPHealthy(ctx, url, time.Duration(waitSec)*time.Second); err != nil {
			return err
		}
		reporter.log(ctx, `✔ 健康检查通过`)
	}
	return nil
}

func fallbackText(value, fallback string) string {
	if strings.Compare(strings.TrimSpace(value), ``) == 0 {
		return fallback
	}
	return strings.TrimSpace(value)
}
