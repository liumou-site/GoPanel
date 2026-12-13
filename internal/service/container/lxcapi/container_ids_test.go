package lxcapi

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func withTempLXCPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldVal := pathVal
	pathOnce = sync.Once{}
	pathVal = ``
	t.Setenv(`LXC_PATH`, dir)
	t.Cleanup(func() {
		pathOnce = sync.Once{}
		pathOnce.Do(func() { pathVal = oldVal })
	})
	return dir
}

func TestContainerIDsAutoAssignAndPrune(t *testing.T) {
	dir := withTempLXCPath(t)
	ids, err := ensureContainerIDs([]string{`older`, `newer`})
	if err != nil {
		t.Fatalf(`ensure: %v`, err)
	}
	if ids[`older`] != 100 || ids[`newer`] != 101 {
		t.Fatalf(`初始 ID 应从 100 顺序分配，实际 %#v`, ids)
	}
	if _, err := os.Stat(filepath.Join(dir, containerIDStateName)); err != nil {
		t.Fatalf(`状态文件未写入: %v`, err)
	}
	again, err := ensureContainerIDs([]string{`older`, `newer`})
	if err != nil {
		t.Fatalf(`reload: %v`, err)
	}
	if again[`older`] != 100 || again[`newer`] != 101 {
		t.Fatalf(`重复读取后 ID 应稳定，实际 %#v`, again)
	}
	if err := renameContainerID(`older`, `renamed`); err != nil {
		t.Fatalf(`rename: %v`, err)
	}
	if got, err := containerID(`renamed`); err != nil || got != 100 {
		t.Fatalf(`重命名后 ID 应保持 100，实际 %d, %v`, got, err)
	}
}

func TestContainerIDsNewAfterDeleteKeepsWatermark(t *testing.T) {
	_ = withTempLXCPath(t)
	if _, err := ensureContainerIDs([]string{`a`}); err != nil {
		t.Fatalf(`ensure: %v`, err)
	}
	if _, err := ensureContainerIDs([]string{`b`}); err != nil {
		t.Fatalf(`ensure b: %v`, err)
	}
	if err := releaseContainerID(`a`); err != nil {
		t.Fatalf(`release: %v`, err)
	}
	if err := pruneContainerIDs([]string{`b`}); err != nil {
		t.Fatalf(`prune: %v`, err)
	}
	ids, err := ensureContainerIDs([]string{`c`})
	if err != nil {
		t.Fatalf(`ensure c: %v`, err)
	}
	if ids[`c`] != 102 {
		t.Fatalf(`删除后新容器应继续自增到 102，实际 %#v`, ids)
	}
}

func TestContainerIDStateCorrection(t *testing.T) {
	dir := withTempLXCPath(t)
	body := []byte(`{"next_id": 1, "ids": {"bad": 0, "dup": 200, "ok": 100}}`)
	if err := os.WriteFile(filepath.Join(dir, containerIDStateName), body, 0o600); err != nil {
		t.Fatalf(`write state: %v`, err)
	}
	ids, err := ensureContainerIDs([]string{`new`})
	if err != nil {
		t.Fatalf(`ensure: %v`, err)
	}
	if ids[`new`] != 201 {
		t.Fatalf(`水位应按最大合法 ID 修正到 201，实际 %#v`, ids)
	}
	if _, ok := ids[`bad`]; ok {
		t.Fatalf(`非法 ID 应被清理: %#v`, ids)
	}
}
