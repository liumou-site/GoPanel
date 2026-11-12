package kv

import "testing"

func TestKVTableName(t *testing.T) {
	if got := (KV{}).TableName(); got != "nging_kv" {
		t.Fatalf("KV.TableName() = %q，期望 nging_kv", got)
	}
}
