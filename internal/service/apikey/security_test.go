package apikey

import (
	"strings"
	"testing"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

func TestAPIKeyHashStorageAndMasking(t *testing.T) {
	newAPIKeyTestDB(t)
	if err := SetEnabled(true); err != nil {
		t.Fatalf(`开启 API Key 功能失败: %v`, err)
	}
	created, err := Create(CreateInput{
		Name: `hash-test`, Whitelist: []string{`192.0.2.1`}, CreatedBy: `admin`,
		Permissions: []Permission{{Resource: `dashboard`, Actions: []string{`read`}}},
	})
	if err != nil {
		t.Fatalf(`创建失败: %v`, err)
	}
	if !strings.HasPrefix(created.Key, KeyPrefix) || strings.Compare(created.KeyMask, ``) == 0 {
		t.Fatalf(`创建响应应返回一次明文与脱敏值: %+v`, created)
	}
	list := List()
	if len(list) != 1 || strings.Compare(list[0].Key, ``) != 0 || strings.Contains(list[0].KeyMask, created.Key) {
		t.Fatalf(`列表必须脱敏且不返回明文: %+v`, list)
	}
	raw, ok, err := kvrepo.New().GetValue(kvType, kvKeysKey)
	if err != nil || !ok {
		t.Fatalf(`读取存储失败: ok=%v err=%v`, ok, err)
	}
	if strings.Contains(raw, created.Key) || !strings.Contains(raw, `key_hash`) {
		t.Fatalf(`持久化内容不得含明文密钥且应存摘要: %s`, raw)
	}
	if _, ok := VerifyIdentity(created.Key, `192.0.2.1`); !ok {
		t.Fatal(`新密钥应通过鉴权`)
	}
	rotated, err := Rotate(created.ID)
	if err != nil || strings.Compare(rotated.Key, created.Key) == 0 {
		t.Fatalf(`轮换失败: %v`, err)
	}
	if _, ok := VerifyIdentity(created.Key, `192.0.2.1`); ok {
		t.Fatal(`轮换后旧密钥应立即失效`)
	}
	if _, ok := VerifyIdentity(rotated.Key, `192.0.2.1`); !ok {
		t.Fatal(`轮换后新密钥应生效`)
	}
}

func TestAPIKeyExpiryRejected(t *testing.T) {
	newAPIKeyTestDB(t)
	expired := time.Now().Add(-time.Minute).Unix()
	setCacheForTest(&state{Enabled: true, Keys: []Key{{
		ID: `expired`, KeyHash: hashKey(KeyPrefix + `expired`), Enabled: true,
		Whitelist: []string{`192.0.2.1`}, CreatedBy: `admin`, ExpiresAt: expired,
	}}})
	t.Cleanup(func() { setCacheForTest(nil) })
	if _, ok := VerifyIdentity(KeyPrefix+`expired`, `192.0.2.1`); ok {
		t.Fatal(`过期 Key 不应通过鉴权`)
	}
	if _, err := Create(CreateInput{
		Name: `bad-expiry`, Whitelist: []string{`192.0.2.1`}, CreatedBy: `admin`,
		Permissions: []Permission{{Resource: `dashboard`, Actions: []string{`read`}}},
		ExpiresAt:   expired,
	}); err == nil {
		t.Fatal(`创建时过期时间早于当前时间应被拒绝`)
	}
}
