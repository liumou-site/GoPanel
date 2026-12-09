package container

import (
	"strings"
	"testing"
)

// TestEgressPolicyTableName 表名是仓储查询与迁移的稳定契约，改名会让历史策略失联。
func TestEgressPolicyTableName(t *testing.T) {
	if strings.Compare(EgressPolicyTable, `container_egress_policy`) != 0 {
		t.Fatalf(`策略表名被改动: %q`, EgressPolicyTable)
	}
	var policy EgressPolicy
	if got := policy.TableName(); strings.Compare(got, EgressPolicyTable) != 0 {
		t.Fatalf(`TableName() = %q，期望 %q`, got, EgressPolicyTable)
	}
}
