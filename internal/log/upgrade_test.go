package logger

import (
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// 升级检测日志双写：upgrade.log 专用文件 + 主日志 gopanel.log 内容一致
func TestUpgradeDualWritesMainAndDedicated(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvLogDir, dir)
	t.Setenv(EnvLogOutput, `console,file`)
	Init()
	defer Close()

	UpgradeInfo(`发现新版本`, zap.String(`version`, `5.2.12`))
	UpgradeWarn(`检查更新失败`, zap.String(`phase`, `probe`))
	UpgradeError(`下载升级包失败`, zap.String(`reason`, `network`))
	Sync()
	SyncUpgrade()

	for _, file := range []string{upgradeLogFile, defaultLogFile} {
		content := readFileOrFail(t, filepath.Join(dir, file))
		for _, want := range []string{
			`"message":"发现新版本"`,
			`"version":"5.2.12"`,
			`"message":"检查更新失败"`,
			`"message":"下载升级包失败"`,
			`"reason":"network"`,
		} {
			if !strings.Contains(content, want) {
				t.Fatalf("%s 应双写 %s，实际内容: %s", file, want, content)
			}
		}
	}
}

// 追加语义：upgrade.log 跨「重新初始化」保留升级历史（不截断）
func TestUpgradeLogAppendsAcrossReset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvLogDir, dir)
	t.Setenv(EnvLogOutput, `file`)

	Init()
	UpgradeInfo(`第一次升级记录`)
	SyncUpgrade()
	Close()

	Init()
	defer Close()
	UpgradeInfo(`第二次升级记录`)
	SyncUpgrade()

	content := readFileOrFail(t, filepath.Join(dir, upgradeLogFile))
	if !strings.Contains(content, `第一次升级记录`) || !strings.Contains(content, `第二次升级记录`) {
		t.Fatalf("upgrade.log 应追加保留两次升级记录，实际内容: %s", content)
	}
}
