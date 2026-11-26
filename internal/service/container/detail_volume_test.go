package container

import "testing"

func TestApplyVolumeContainers(t *testing.T) {
	d := buildVolumeDetail(nil)
	if d.RefCount != volumeUsageUnknown {
		t.Fatalf(`空详情用量应为未知: %d`, d.RefCount)
	}

	// 无引用：归一为空切片，引用数字段保持不变（system df 已给 0 时不要覆盖）
	refs := applyVolumeContainers(d, nil)
	if refs == nil || len(refs) != 0 {
		t.Fatalf(`无引用应返回空切片: %+v`, refs)
	}

	// 有引用且 system df 未统计：用引用数兜底
	d = buildVolumeDetail(nil)
	refs = applyVolumeContainers(d, []VolumeContainer{
		{ID: "c1", Name: "web", State: "running", Destination: "/data", ReadOnly: false},
	})
	if len(refs) != 1 || d.RefCount != 1 {
		t.Fatalf(`引用数未兜底: refs=%+v ref=%d`, refs, d.RefCount)
	}

	// system df 已给出用量：不覆盖
	d = buildVolumeDetail(nil)
	d.RefCount = 5
	applyVolumeContainers(d, []VolumeContainer{{ID: "c1", Name: "web"}})
	if d.RefCount != 5 {
		t.Fatalf(`已有引用数不应被覆盖: %d`, d.RefCount)
	}
}
