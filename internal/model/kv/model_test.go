package kv

import (
	"strings"
	"testing"
)

func TestKVTableName(t *testing.T) {
	if got := (KV{}).TableName(); strings.Compare(got, "gopanel_kv") != 0 {
		t.Fatalf("KV.TableName() = %q，期望 gopanel_kv", got)
	}
}
