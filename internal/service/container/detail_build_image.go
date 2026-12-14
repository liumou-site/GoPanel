// detail_build_image.go 镜像 inspect 结果到详情视图的纯函数。
package container

import (
	"sort"

	"github.com/moby/moby/api/types/image"
)

// buildImageDetail 由镜像 inspect 结果构造镜像详情视图。
func buildImageDetail(res *image.InspectResponse) *ImageDetail {
	if res == nil {
		return &ImageDetail{}
	}
	d := &ImageDetail{
		ID:           res.ID,
		Tags:         append([]string{}, res.RepoTags...),
		Digests:      append([]string{}, res.RepoDigests...),
		SizeBytes:    res.Size,
		Created:      res.Created,
		Architecture: res.Architecture,
		Variant:      res.Variant,
		OS:           res.Os,
		OSVersion:    res.OsVersion,
		Author:       res.Author,
		Comment:      res.Comment,
		LastTagTime:  formatTime(res.Metadata.LastTagTime),
	}
	if cfg := res.Config; cfg != nil {
		d.Entrypoint = joinSlice(cfg.Entrypoint)
		d.Cmd = joinSlice(cfg.Cmd)
		d.WorkingDir = cfg.WorkingDir
		d.User = cfg.User
		d.Env = append([]string{}, cfg.Env...)
		d.Labels = kvStrings(cfg.Labels)
		d.ExposedPorts = keySet(cfg.ExposedPorts)
		d.Volumes = keySet(cfg.Volumes)
	}
	return d
}

// keySet 把 struct{} 集合的键渲染为排序后的字符串列表。
func keySet(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
