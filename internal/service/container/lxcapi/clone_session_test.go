package lxcapi

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// prepareCloneFixtures 准备可克隆的 beta 容器 rootfs 与独立磁盘根目录。
func prepareCloneFixtures(t *testing.T) (lxcDir, diskRoot string) {
	t.Helper()
	root := setupFakeLXC(t)
	lxcDir = filepath.Join(root, `lxc`)
	diskRoot = filepath.Join(root, `disk`)
	t.Setenv(`GOPANEL_LXC_DISK_DIR`, diskRoot)
	rootfs := filepath.Join(lxcDir, `beta`, `rootfs`)
	if err := os.MkdirAll(filepath.Join(rootfs, `etc`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootfs, `etc`, `hostname`), []byte("beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return lxcDir, diskRoot
}

func TestCloneSessionStages(t *testing.T) {
	lxcDir, _ := prepareCloneFixtures(t)
	sess, err := PrepareClone(CloneContainerOptions{Name: `beta`, NewName: `gamma`, Start: true})
	if err != nil {
		t.Fatalf(`PrepareClone: %v`, err)
	}
	if sess.SourceName() != `beta` || sess.NewName() != `gamma` || sess.RootfsType() != `dir` || sess.SourceWasRunning() {
		t.Fatalf(`会话状态不正确: %+v`, sess)
	}
	if sess.RootfsCopyTotal() <= 0 {
		t.Fatalf(`rootfs 总大小应大于 0`)
	}
	var progressCalls int
	var lastDone, lastTotal int64
	if err := sess.CopyRootfs(func(done, total int64) {
		progressCalls++
		lastDone, lastTotal = done, total
	}); err != nil {
		t.Fatalf(`CopyRootfs: %v`, err)
	}
	if progressCalls == 0 || lastTotal <= 0 || lastDone != lastTotal {
		t.Fatalf(`复制进度回调不正确: calls=%d done=%d total=%d`, progressCalls, lastDone, lastTotal)
	}
	if copied, err := sess.CopyDataDisks(); err != nil || len(copied) != 0 {
		t.Fatalf(`无附加磁盘时应返回空列表: copied=%v err=%v`, copied, err)
	}
	if _, err := sess.WriteConfig(); err != nil {
		t.Fatalf(`WriteConfig: %v`, err)
	}
	sess.RestoreSource()
	started, startErr := sess.StartNew()
	res := sess.Result(started, startErr)
	if !res.Started || res.StartError != `` || res.NewName != `gamma` || res.RootfsType != `dir` {
		t.Fatalf(`克隆结果不正确: %+v`, res)
	}
	cfg, err := os.ReadFile(filepath.Join(lxcDir, `gamma`, `config`))
	if err != nil {
		t.Fatalf(`读取克隆配置失败: %v`, err)
	}
	if !strings.Contains(string(cfg), `lxc.uts.name = gamma`) {
		t.Fatalf(`克隆配置未改写容器名: %s`, string(cfg))
	}
	copiedFile, err := os.ReadFile(filepath.Join(lxcDir, `beta`, `rootfs`, `etc`, `hostname`))
	if err != nil || string(copiedFile) != "beta\n" {
		t.Fatalf(`源 rootfs 内容未受影响: %q err=%v`, string(copiedFile), err)
	}
}

func TestCloneSessionAbortCleansNewContainer(t *testing.T) {
	lxcDir, _ := prepareCloneFixtures(t)
	sess, err := PrepareClone(CloneContainerOptions{Name: `beta`, NewName: `delta`})
	if err != nil {
		t.Fatalf(`PrepareClone: %v`, err)
	}
	if err := sess.CopyRootfs(nil); err != nil {
		t.Fatalf(`CopyRootfs: %v`, err)
	}
	err = sess.Abort(`复制附加磁盘失败`, errors.New(`disk boom`))
	if err == nil || !strings.Contains(err.Error(), `复制附加磁盘失败`) {
		t.Fatalf(`Abort 应返回带阶段名的错误: %v`, err)
	}
	if _, statErr := os.Stat(filepath.Join(lxcDir, `delta`)); !os.IsNotExist(statErr) {
		t.Fatalf(`Abort 应删除新容器目录: %v`, statErr)
	}
	if _, statErr := os.Stat(containerDiskRoot(sess.ContainerID())); !os.IsNotExist(statErr) {
		t.Fatalf(`Abort 应清理新容器磁盘目录: %v`, statErr)
	}
	st, stateErr := readContainerIDState()
	if stateErr != nil {
		t.Fatalf(`读取容器 ID 状态失败: %v`, stateErr)
	}
	if _, ok := st.IDs[`delta`]; ok {
		t.Fatalf(`Abort 应释放新容器 ID 映射: %+v`, st.IDs)
	}
}
