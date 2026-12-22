// store_installed_task_test.go 已安装视图补充当前安装任务 ID 的基础回归。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestFillInstalledInstallTasksSkipsNonInstalling(t *testing.T) {
	views := []*storedata.InstalledView{
		nil,
		{Ident: `app-a`, Status: `installed`},
		{Ident: `app-b`, Status: `failed`},
	}
	fillInstalledInstallTasks(views)
	if views[0] != nil {
		t.Fatal("nil 视图不应被处理")
	}
	for _, view := range views[1:] {
		if strings.Compare(view.InstallTaskId, ``) != 0 {
			t.Fatalf("非安装中记录不应填充安装任务 ID: %+v", view)
		}
	}
}
