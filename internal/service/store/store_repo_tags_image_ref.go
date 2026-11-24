// store_repo_tags_image_ref.go 按安装向导当前选择的镜像地址取 tag。
//
// 应用快照按「应用」缓存，不区分镜像源：用户把「镜像源」参数改成别的仓库后，
// 手动刷新必须直接查新仓库，不能继续回落到应用默认镜像的快照。
package service

import "fmt"

// storeImageRefTags 按指定镜像地址查 tag：只认仓库（host/path），tag 部分忽略。
// 标准 Registry v2 链路本身支持 CNB 公开/带令牌镜像，与默认取数口径一致。
func storeImageRefTags(image string) (*StoreRepoTagsResult, error) {
	host, path, ok := storeImageRepo(image)
	if !ok {
		return nil, fmt.Errorf(`镜像地址无法识别: %s`, image)
	}
	result, err := storeImageV2TagFetcher(host, path)
	if err != nil {
		return nil, fmt.Errorf(`镜像 %s：%v`, image, err)
	}
	if result == nil || len(result.Tags) == 0 {
		return nil, fmt.Errorf(`镜像 %s 在仓库中暂无可用 tag`, image)
	}
	return result, nil
}
