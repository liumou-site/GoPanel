// container_update_test.go 在线更新容器规格：参数校验、请求体透传与告警返回。
package container

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/moby/moby/api/types/container"
)

func TestUpdateContainer(t *testing.T) {
	f := newFakeEngine(t)
	var got container.UpdateConfig
	f.handle(`POST`, `/containers/c11111111111/update`, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf(`解析更新请求失败: %v`, err)
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write([]byte(`{"Warnings":["memory swap disabled"]}`))
	})
	s := &Service{}
	stubCollect(s)
	cpu := 1.5
	mem := int64(512 << 20)
	swap := int64(1024 << 20)
	res, err := s.UpdateContainer(containerdata.ContainerUpdateOptions{
		Ref: `c11111111111`, NanoCPUs: &cpu, MemoryBytes: &mem,
		MemorySwapBytes: &swap, RestartPolicy: `unless-stopped`,
	})
	if err != nil {
		t.Fatalf(`UpdateContainer 不应报错: %v`, err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], `swap`) {
		t.Errorf(`告警未透传: %+v`, res.Warnings)
	}
	if got.Resources.NanoCPUs != 1_500_000_000 || got.Resources.Memory != mem || got.Resources.MemorySwap != swap {
		t.Errorf(`资源请求体错误: %+v`, got.Resources)
	}
	if strings.Compare(string(got.RestartPolicy.Name), `unless-stopped`) != 0 {
		t.Errorf(`重启策略错误: %+v`, got.RestartPolicy)
	}
}

func TestUpdateContainerRejectsInvalid(t *testing.T) {
	s := &Service{}
	neg := int64(-1)
	cpu := -0.5
	cases := []struct {
		name string
		opt  containerdata.ContainerUpdateOptions
		want string
	}{
		{name: `空容器`, opt: containerdata.ContainerUpdateOptions{}, want: `容器 ID`},
		{name: `负内存`, opt: containerdata.ContainerUpdateOptions{Ref: `c1`, MemoryBytes: &neg}, want: `内存上限`},
		{name: `负 CPU`, opt: containerdata.ContainerUpdateOptions{Ref: `c1`, NanoCPUs: &cpu}, want: `CPU 核数`},
		{name: `非法策略`, opt: containerdata.ContainerUpdateOptions{Ref: `c1`, RestartPolicy: `sometimes`}, want: `重启策略`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.UpdateContainer(tc.opt); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf(`错误 = %v，期望包含 %q`, err, tc.want)
			}
		})
	}
}

func TestUpdateContainerSwapLessThanMemory(t *testing.T) {
	s := &Service{}
	mem := int64(1024 << 20)
	swap := int64(512 << 20)
	_, err := s.UpdateContainer(containerdata.ContainerUpdateOptions{
		Ref: `c1`, MemoryBytes: &mem, MemorySwapBytes: &swap,
	})
	if err == nil || !strings.Contains(err.Error(), `Swap 上限`) {
		t.Fatalf(`应拒绝 swap < memory，实际 %v`, err)
	}
}
