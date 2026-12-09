// pathguard_test.go 路径围栏追加白名单的校验与归一。
package config

import (
	"strings"
	"testing"
)

// 合法绝对路径：归一（Clean + 去重）后原样保留。
func TestValidatePathGuardDirs(t *testing.T) {
	pg := PathGuard{Dirs: []string{`/srv/www/`, ` /opt/apps `, `/srv/www`, ``}}
	err := validatePathGuardDirs(&pg)
	if err == nil || !strings.Contains(err.Error(), `空条目`) {
		t.Fatalf("空条目应报错: %v", err)
	}

	pg = PathGuard{Dirs: []string{`/srv/www/`, ` /opt/apps `, `/srv/www`}}
	if err := validatePathGuardDirs(&pg); err != nil {
		t.Fatalf("合法条目不应报错: %v", err)
	}
	if len(pg.Dirs) != 2 {
		t.Fatalf("重复项应被折叠: %v", pg.Dirs)
	}
	if strings.Compare(pg.Dirs[0], `/srv/www`) != 0 || strings.Compare(pg.Dirs[1], `/opt/apps`) != 0 {
		t.Fatalf("条目应 Clean 后保留: %v", pg.Dirs)
	}
}

// 相对路径与根目录 "/" 属于误配，直接拒绝。
func TestValidatePathGuardDirsRejects(t *testing.T) {
	for _, dirs := range [][]string{{`data/store`}, {`/`}, {`/srv/../..`}, {`   `}} {
		pg := PathGuard{Dirs: dirs}
		if err := validatePathGuardDirs(&pg); err == nil {
			t.Errorf("pathguard.dirs = %v 应被拒绝", dirs)
		}
	}
}

// 空配置不报错（默认关闭追加，仅用固定目录）。
func TestValidatePathGuardDirsEmpty(t *testing.T) {
	pg := PathGuard{}
	if err := validatePathGuardDirs(&pg); err != nil {
		t.Fatalf("空配置不应报错: %v", err)
	}
}
