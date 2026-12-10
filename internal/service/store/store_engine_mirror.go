// store_engine_mirror.go 容器引擎首次安装时的镜像加速初始化。
//
// 商店安装 Podman / Kiri 时，把「容器管理 → 镜像加速」里当前生效的面板镜像池
// 写进引擎自己的配置：
//   - Podman：生成 registries.conf，并把静态包里的 helper / storage 路径一起
//     固化成独立配置，避免安装目录里的二进制找不到 conmon / crun；
//   - Kiri：写 Kiri daemon 的 registry-mirrors，保留已有 insecure-registries。
//
// 只在首次安装执行（升级沿用用户后来的配置），且已有非空镜像加速时不覆盖。
package service

import (
	"context"
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// taskStepEngineMirror 首次安装后初始化目标引擎的镜像加速配置。
// engine_mirror 为空或本次是升级时直接跳过；面板镜像池为空时 Kiri 不写空配置，
// Podman 仍会生成运行所需的 helper / storage 配置。
func (s *StoreService) taskStepEngineMirror(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		engine := strings.TrimSpace(tc.spec.EngineMirror)
		if strings.Compare(engine, ``) == 0 || tc.req.Upgrade {
			return nil
		}
		mirrors := storePanelMirrorHosts()
		switch engine {
		case storeEngineKindKiri:
			return storeEngineMirrorKiri(r, mirrors)
		case storeEngineKindPodman:
			return storeEngineMirrorPodman(tc, r, mirrors)
		default:
			return fmt.Errorf(`engine_mirror=%q 未实现镜像加速初始化`, engine)
		}
	}
}

// storePanelMirrorHosts 读取面板当前生效的镜像池并归一化为「主机[:端口]」。
// 未手动配置时会取自动站点池；上游不可用或池为空都按空处理，安装不因此中断。
func storePanelMirrorHosts() []string {
	pool := containersvc.PanelPullMirrors()
	out := make([]string, 0, len(pool))
	seen := make(map[string]struct{}, len(pool))
	for _, raw := range pool {
		host := containersettings.NormalizeImageMirror(raw)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		if _, dup := seen[host]; dup {
			continue
		}
		seen[host] = struct{}{}
		out = append(out, host)
	}
	return out
}

// storeEngineKindKiri 把镜像池写入 Kiri 的 registry-mirrors（Kiri 自动热加载）。
// 已有非空加速列表时不覆盖，保留用户后续在 Kiri 配置页做的修改。
func storeEngineMirrorKiri(r *tasksvc.Runner, mirrors []string) error {
	cfg, err := containersettings.KiriConfigGet()
	if err != nil {
		return fmt.Errorf(`读取 Kiri 配置失败（不写入，避免覆盖现有配置）: %w`, err)
	}
	if len(cfg.RegistryMirrors) > 0 {
		r.Logf(`Kiri 已有镜像加速（%d 个），保留现有配置`, len(cfg.RegistryMirrors))
		return nil
	}
	urls := storeKiriMirrorURLs(mirrors)
	if len(urls) == 0 {
		r.Logf(`面板镜像池为空，跳过 Kiri 镜像加速初始化`)
		return nil
	}
	saved, err := containersettings.KiriConfigSave(settingsdata.SaveKiriConfigRequest{
		RegistryMirrors:    urls,
		InsecureRegistries: cfg.InsecureRegistries,
	})
	if err != nil {
		return fmt.Errorf(`写入 Kiri 镜像加速失败: %w`, err)
	}
	r.Logf(`Kiri 镜像加速已初始化：%s（配置 %s）`, strings.Join(saved.RegistryMirrors, `、`), saved.Path)
	return nil
}

// storeKiriMirrorURLs 把镜像池的主机[:端口] 转成 Kiri registry-mirrors 使用的 URL。
// 面板镜像池保存时已经去掉了协议，这里统一补 https://；用户显式写了协议的保留原样。
func storeKiriMirrorURLs(mirrors []string) []string {
	out := make([]string, 0, len(mirrors))
	for _, host := range mirrors {
		host = strings.TrimSpace(host)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		if strings.HasPrefix(host, `http://`) || strings.HasPrefix(host, `https://`) {
			out = append(out, host)
			continue
		}
		out = append(out, `https://`+host)
	}
	return out
}
