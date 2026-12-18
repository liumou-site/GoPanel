// store_runner.go 供 runner-go 部署端联动与自动更新复用的商店服务能力。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

// InstalledMatchingImages 返回 compose 镜像清单与目标镜像有交集的已安装应用。
// 仅处理 Docker 类型应用；解析失败的应用跳过，不阻断其余匹配。
func (s *StoreService) InstalledMatchingImages(images []string) []*storedata.Installed {
	targets := make(map[string]struct{}, len(images))
	for _, image := range images {
		if key := normalizeImageKey(image); len(key) != 0 {
			targets[key] = struct{}{}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		return nil
	}
	matched := make([]*storedata.Installed, 0)
	for _, inst := range rows {
		if strings.Compare(strings.ToLower(inst.Type), `docker`) != 0 || len(strings.TrimSpace(inst.WorkDir)) == 0 {
			continue
		}
		refs, err := storeComposeImages(inst.WorkDir)
		if err != nil {
			continue
		}
		for _, ref := range refs {
			if _, ok := targets[normalizeImageKey(ref)]; ok {
				matched = append(matched, inst)
				break
			}
		}
	}
	return matched
}

// normalizeImageKey 归一化镜像引用用于匹配：去掉摘要与 docker.io 默认前缀。
func normalizeImageKey(ref string) string {
	ref = strings.TrimSpace(ref)
	if idx := strings.IndexByte(ref, '@'); idx > 0 {
		ref = ref[:idx]
	}
	ref = strings.TrimPrefix(ref, `docker.io/library/`)
	ref = strings.TrimPrefix(ref, `docker.io/`)
	return strings.TrimSpace(ref)
}
