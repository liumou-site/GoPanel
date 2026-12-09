package upgrade

import (
	"os"
	"strings"
	"testing"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
)

// 命令行升级的服务层决策：是否需要下载、取消待生效升级包。

// writeFile 写测试用文件
func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// exists 判断文件是否存在
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestShouldDownload(t *testing.T) {
	svc := &Service{}
	base := upgradedata.Info{HasUpdate: true, DownloadURL: `https://example.com/x.tar.gz`}
	if !svc.shouldDownload(base) {
		t.Fatal("有新版本且有附件地址时应下载")
	}

	// 已是最新
	latest := base
	latest.HasUpdate = false
	if svc.shouldDownload(latest) {
		t.Fatal("已是最新时不应下载")
	}
	// 版本被用户忽略：命令行的语义是「不打扰」，连同下载一起跳过
	ignored := base
	ignored.Ignored = true
	if svc.shouldDownload(ignored) {
		t.Fatal("被忽略的版本不应下载")
	}
	// 无可用附件（manual 形态）：只提示手动下载
	manual := base
	manual.DownloadURL = ``
	if svc.shouldDownload(manual) {
		t.Fatal("无附件地址时不应下载")
	}
}

func TestClearPending(t *testing.T) {
	dir := t.TempDir()
	target := dir + `/` + pendingFileName
	if err := writeFile(target, `pending`); err != nil {
		t.Fatal(err)
	}
	// 程序路径注入：pendingFilePath() 取可执行文件同目录
	executablePathHook = func() string { return dir + `/GoPanel` }
	t.Cleanup(func() { executablePathHook = nil })

	svc := &Service{}
	if !svc.ClearPending() {
		t.Fatal("存在升级包时应返回 true")
	}
	if exists(target) {
		t.Fatal("升级包应已被删除")
	}
	// 幂等：没有升级包时返回 false，且不报错
	if svc.ClearPending() {
		t.Fatal("没有升级包时应返回 false")
	}
	if status := svc.Progress().Status; strings.Compare(status, statusIdle) != 0 {
		t.Fatalf("取消后进度状态应回到 idle，实际 %s", status)
	}
}
