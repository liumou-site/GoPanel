// compose_delete_images.go 编排删除时删除关联镜像（勾选项）。
//
// 镜像清单优先取 compose config 解析结果（含 .env 插值），失败回退 YAML 直析；
// 仍无法解析（如编排文件已被外部删除）时使用待删除容器实际使用的镜像。
// 删除沿用 docker rmi 语义（不带 force）：仍被其他容器使用的镜像会被守护进程
// 拒绝并自动保留，单个失败不阻断编排删除。
package container

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// composeDeleteImageRefs 收集本次编排删除要删除的镜像引用。
func composeDeleteImageRefs(configs map[string]struct{}, target EngineTarget, containerImages map[string]struct{}) []string {
	refs := composeConfigImageRefs(configs, target)
	if len(refs) > 0 {
		return refs
	}
	return sortedKeySet(containerImages)
}

// composeConfigImageRefs 从编排配置文件解析镜像清单（compose config 优先，YAML 回退）。
func composeConfigImageRefs(configs map[string]struct{}, target EngineTarget) []string {
	for _, cfg := range sortedKeySet(configs) {
		if refs, err := composeConfigImages(cfg, target); err == nil && len(refs) > 0 {
			return refs
		}
		if refs := composeYAMLImageRefs(cfg); len(refs) > 0 {
			return refs
		}
	}
	return nil
}

// composeYAMLImageRefs 直接解析 compose YAML 的 services[].image（读取同目录 .env 插值）。
func composeYAMLImageRefs(configPath string) []string {
	raw, err := os.ReadFile(configPath) // #nosec G304 -- 配置文件路径来自 compose 项目 label / 约定目录
	if err != nil {
		return nil
	}
	env, err := loadEnvFile(filepath.Join(filepath.Dir(configPath), envfile.FileName))
	if err != nil {
		env = map[string]string{}
	}
	refs, _, err := composeYAMLImagesWithEnv(string(raw), env)
	if err != nil {
		return nil
	}
	return refs
}

// removeComposeImages 删除编排关联镜像；仍被占用的镜像删除失败仅告警保留。
func removeComposeImages(ctx context.Context, cli *client.Client, project string, refs []string) {
	removed, kept := 0, 0
	for _, ref := range refs {
		if strings.Compare(strings.TrimSpace(ref), ``) == 0 {
			continue
		}
		if _, err := cli.ImageRemove(ctx, ref, client.ImageRemoveOptions{}); err != nil {
			kept++
			logger.Warn(`编排关联镜像删除失败（可能仍被其他容器使用），已保留`,
				zap.String(`project`, project), zap.String(`image`, ref), zap.Error(err))
			continue
		}
		removed++
		logger.Info(`编排关联镜像已删除`, zap.String(`project`, project), zap.String(`image`, ref))
	}
	if len(refs) > 0 {
		logger.Info(`编排关联镜像清理完成`,
			zap.String(`project`, project), zap.Int(`removed`, removed), zap.Int(`kept`, kept))
	}
}

// sortedKeySet 返回集合的升序切片（保持遍历与删除顺序稳定）。
func sortedKeySet(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		if strings.Compare(strings.TrimSpace(key), ``) != 0 {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
