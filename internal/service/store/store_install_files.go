// store_install_files.go 安装落盘与启动：compose/.env 写入、docker compose 启动、变量格式化。
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// writePlanFiles 把渲染结果写入应用工作目录（compose.yaml + .env + .env.example）。
// .env 按统一规范明文落盘：已有条目不丢，同名键就地覆盖（值未变化则原样保留）。
func (s *StoreService) writePlanFiles(plan *StoreInstallPlan, workDir string) error {
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return fmt.Errorf(`创建应用目录失败: %w`, err)
	}
	if strings.Compare(plan.Compose, ``) != 0 {
		file := filepath.Join(workDir, `compose.yaml`)
		if err := os.WriteFile(file, []byte(plan.Compose), 0o600); err != nil {
			return fmt.Errorf(`写入编排文件失败: %w`, err)
		}
	}
	existing, err := envfile.Read(plan.EnvFile)
	if err != nil {
		return fmt.Errorf(`读取变量文件失败: %w`, err)
	}
	written, err := envfile.WriteFile(plan.EnvFile, existing, plan.Vars)
	if err != nil {
		return fmt.Errorf(`写入变量文件失败: %w`, err)
	}
	plan.EnvWritten = written
	// 脱敏模板：仅首次生成，用户改过就不再覆盖
	if _, err := envfile.WriteExample(plan.ExampleFile, plan.Vars); err != nil {
		logger.Warn(`写入变量模板失败`, zap.String(`file`, plan.ExampleFile), zap.Error(err))
	}
	return nil
}

// startStoreCompose 安装后按需启动容器：编排文件落盘后由面板原生执行
// docker compose up -d（不再执行应用脚本）。未勾选自动启动或缺少编排文件时
// 只返回提示日志，不视为错误。
func (s *StoreService) startStoreCompose(ctx context.Context, r *tasksvc.Runner, plan *StoreInstallPlan, autoStart bool) (string, error) {
	if strings.Compare(plan.Compose, ``) == 0 {
		return `该应用未提供 compose 模板，未执行启动；请在应用目录补充 compose.yaml 后手动执行 docker compose -f compose.yaml up -d`, nil
	}
	if !autoStart {
		return `编排文件与变量已落盘（未勾选自动启动）；如需启动，请执行 docker compose -f compose.yaml up -d`, nil
	}
	workDir := filepath.Dir(plan.EnvFile)
	out, err := runStoreComposeInTask(ctx, r, workDir, `up`, `-d`)
	if err != nil {
		return out, composeErrWithOutput(err, out)
	}
	return out, nil
}

// formatStoreVars 把变量转换为 KEY=VALUE 列表
func formatStoreVars(values []StoreVariable) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		// 快照与 .env 共用同一套引号/转义规则，前端 parseEnvPairs 可无损还原特殊字符。
		out = append(out, envfile.Format(v.Key, v.Value))
	}
	return out
}

// customEnvKeys 返回 .env 中不属于本次安装变量的键（升序，最多列出 5 个）。
func customEnvKeys(existing string, vars map[string]string) []string {
	custom := make([]string, 0)
	for _, key := range envfile.Keys(existing) {
		if _, ok := vars[key]; !ok {
			custom = append(custom, key)
		}
	}
	if len(custom) > 5 {
		custom = append(custom[:5], `…`)
	}
	return custom
}
