package sshfs

import "testing"

func TestMountTableName(t *testing.T) {
	if got := (Mount{}).TableName(); got != "sshfs_mount" {
		t.Fatalf("Mount.TableName() = %q，期望 sshfs_mount", got)
	}
}
