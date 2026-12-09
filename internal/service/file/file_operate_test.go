package file

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// 文件管理基础操作：路径解析、目录列表、读写、目录/文件增删改名、复制/移动/权限。

func TestResolveRejectsEscape(t *testing.T) {
	withRoot(t)
	if _, err := Svc.Resolve(`../../etc/passwd`); err == nil {
		t.Fatal("越界路径应被拒绝")
	}
	if _, err := Svc.Resolve(`a/../../b`); err == nil {
		t.Fatal("回退越界路径应被拒绝")
	}
	if _, err := Svc.Resolve(`sub/file.txt`); err != nil {
		t.Fatalf("合法路径不应报错: %v", err)
	}
}

func TestListSortsDirsFirst(t *testing.T) {
	root := withRoot(t)
	writeTestFile(t, filepath.Join(root, "b.txt"), "b")
	writeTestFile(t, filepath.Join(root, "a.txt"), "a")
	writeTestFile(t, filepath.Join(root, "zdir", "x"), "x")
	writeTestFile(t, filepath.Join(root, ".hidden"), "h")

	view, err := Svc.List(filedata.ListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if view.DirCount != 1 || view.FileCount != 2 {
		t.Fatalf("目录/文件计数不符: %+v", view)
	}
	if strings.Compare(view.Entries[0].Name, "zdir") != 0 || strings.Compare(view.Entries[0].Kind, filedata.KindDir) != 0 {
		t.Fatalf("目录应排在最前: %+v", view.Entries[0])
	}
	hidden, err := Svc.List(filedata.ListParams{ShowHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if hidden.FileCount != 3 {
		t.Fatalf("显示隐藏文件后应含 3 个文件: %d", hidden.FileCount)
	}
}

func TestReadWriteContent(t *testing.T) {
	root := withRoot(t)
	writeTestFile(t, filepath.Join(root, "conf", "app.conf"), "key=1")

	view, err := Svc.Read(filedata.ReadParams{Path: `conf/app.conf`})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(view.Content, "key=1") != 0 {
		t.Fatalf("内容不符: %q", view.Content)
	}
	if !view.Truncated {
		// 未超限不应截断
	} else {
		t.Fatal("未超限不应截断")
	}

	if _, err := Svc.Write(filedata.WriteParams{Path: `conf/app.conf`, Content: "key=2"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "conf", "app.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(string(data), "key=2") != 0 {
		t.Fatalf("写回内容不符: %q", data)
	}

	if _, err := Svc.Read(filedata.ReadParams{Path: `conf`}); err == nil {
		t.Fatal("目录不应按文件读取")
	}
}

func TestMkdirCreateRenameDelete(t *testing.T) {
	root := withRoot(t)

	if _, err := Svc.Mkdir(`logs`); err != nil {
		t.Fatal(err)
	}
	if _, err := Svc.Mkdir(`logs`); err == nil {
		t.Fatal("重复创建目录应报错")
	}
	if _, err := Svc.Create(`logs/a.log`); err != nil {
		t.Fatal(err)
	}
	if _, err := Svc.Rename(filedata.TargetParams{Path: `logs/a.log`, Name: `b.log`}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "logs", "b.log")); err != nil {
		t.Fatal("重命名后文件不存在")
	}
	if _, err := Svc.Rename(filedata.TargetParams{Path: `logs/b.log`, Name: `../evil`}); err == nil {
		t.Fatal("重命名越界应被拒绝")
	}

	result, err := Svc.Delete([]string{`logs`, `/`})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Succeeded) != 1 || len(result.Failed) != 1 {
		t.Fatalf("删除结果不符: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(root, "logs")); !os.IsNotExist(err) {
		t.Fatal("目录应已删除")
	}
}

func TestCopyMoveChmod(t *testing.T) {
	root := withRoot(t)
	writeTestFile(t, filepath.Join(root, "src", "f.txt"), "content")
	if err := os.MkdirAll(filepath.Join(root, "dst"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 目标重名且未勾选覆盖 → 失败并给出原因
	if _, err := Svc.Copy(filedata.TransferParams{Paths: []string{`src/f.txt`}, Target: `dst`}); err != nil {
		t.Fatal(err)
	}
	again, err := Svc.Copy(filedata.TransferParams{Paths: []string{`src/f.txt`}, Target: `dst`})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Failed) != 1 {
		t.Fatalf("重名未覆盖应失败: %+v", again)
	}

	moved, err := Svc.Move(filedata.TransferParams{Paths: []string{`src/f.txt`}, Target: `dst`, Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Succeeded) != 1 {
		t.Fatalf("移动应成功: %+v", moved)
	}
	if _, err := os.Stat(filepath.Join(root, "src", "f.txt")); !os.IsNotExist(err) {
		t.Fatal("移动后源文件应不存在")
	}

	// 移动到自身子目录应被拒（先建出该子目录，确保失败原因是「环形移动」而非目录不存在）
	if _, err := Svc.Mkdir(`src/inner`); err != nil {
		t.Fatal(err)
	}
	bad, err := Svc.Move(filedata.TransferParams{Paths: []string{`src`}, Target: `src/inner`})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad.Failed) != 1 {
		t.Fatalf("移动到自身子目录应失败: %+v", bad)
	}

	// Windows 不支持 Unix 权限位，Chmod 断言仅在有权限位语义的平台执行
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		return
	}
	if _, err := Svc.Chmod(filedata.ChmodParams{Paths: []string{`dst`}, Mode: `750`, Recursive: true}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "dst"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o750 {
		t.Fatalf("权限不符: %v", info.Mode().Perm())
	}
	if _, err := Svc.Chmod(filedata.ChmodParams{Paths: []string{`dst`}, Mode: `999`}); err == nil {
		t.Fatal("非法权限值应报错")
	}
}
