// heal_policy.go 容器健康自愈策略的 KV 持久化。
package container

import (
	"encoding/json"
	"strings"
	"sync"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	healPolicyKVKey  = `system.container_heal_policies`
	healPolicyKVType = `system`
)

var healPolicyMu sync.Mutex

// HealPolicyList 读取全部策略。
func HealPolicyList() ([]containerdata.ContainerHealPolicy, error) {
	healPolicyMu.Lock()
	defer healPolicyMu.Unlock()
	return loadHealPolicies()
}

// HealPolicySave 按容器 + 端点覆盖写入一条策略。
func HealPolicySave(policy containerdata.ContainerHealPolicy) error {
	healPolicyMu.Lock()
	defer healPolicyMu.Unlock()
	list, err := loadHealPolicies()
	if err != nil {
		return err
	}
	replaced := false
	for i := range list {
		if strings.EqualFold(list[i].ContainerID, policy.ContainerID) &&
			strings.EqualFold(list[i].Endpoint, policy.Endpoint) {
			list[i] = policy
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, policy)
	}
	return saveHealPolicies(list)
}

func loadHealPolicies() ([]containerdata.ContainerHealPolicy, error) {
	raw, ok, err := kvrepo.New().GetValue(healPolicyKVType, healPolicyKVKey)
	if err != nil || !ok {
		return nil, err
	}
	var stored containerdata.ContainerHealPolicies
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, err
	}
	return stored.Items, nil
}

func saveHealPolicies(list []containerdata.ContainerHealPolicy) error {
	data, err := json.Marshal(containerdata.ContainerHealPolicies{Items: list})
	if err != nil {
		return err
	}
	return kvrepo.New().SetValue(healPolicyKVType, healPolicyKVKey, string(data), `json`)
}
