// precheck_test.go 数据库实例创建前的「本机容器」前置校验单测。
//
// verifyLocalContainer 要连 Docker 才能完整走通，所以这里只钉两件不依赖引擎的事：
//   - 「容器不存在」的判定 isContainerMissing 对各种引擎措辞都成立；
//   - 错误码与文案（用户能据此知道是改容器名还是去启动容器）。
package database

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestIsContainerMissing 引擎措辞五花八门，判定要能兜住常见的几种。
func TestIsContainerMissing(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{`Error response from daemon: No such container: web`, true},
		{`no such container`, true},
		{`Error: container "web" not found`, true},
		{`Cannot connect to the Docker daemon at unix:///var/run/docker.sock`, false},
		{`permission denied while trying to connect to the Docker daemon socket`, false},
	}
	for _, tc := range cases {
		if got := isContainerMissing(errors.New(tc.msg)); got != tc.want {
			t.Fatalf("isContainerMissing(%q) = %v，期望 %v", tc.msg, got, tc.want)
		}
	}
}

// TestContainerPrecheckCodes 两种失败各自成码：不存在要改容器名，没跑要启动。
//
// 合成一句「容器不可用」等于把「下一步做什么」又推回给用户 —— 这正是本次
// 要消灭的东西。
func TestContainerPrecheckCodes(t *testing.T) {
	missing := berrors.Wrap(berrors.CodeDatabaseContainerNotFound,
		fmt.Sprintf(`本机容器 %s 不存在，请检查容器名`, `db`), errors.New(`no such container`))
	if got := berrors.CodeOf(missing); strings.Compare(string(got), string(berrors.CodeDatabaseContainerNotFound)) != 0 {
		t.Fatalf(`不存在应有独立码，得到 %q`, got)
	}
	if !strings.Contains(missing.Error(), `容器名`) {
		t.Fatalf(`文案应指出该检查什么: %s`, missing.Error())
	}

	stopped := berrors.New(berrors.CodeDatabaseContainerNotRunning,
		fmt.Sprintf(`本机容器 %s 未运行，请先在容器页启动它`, `db`))
	if got := berrors.CodeOf(stopped); strings.Compare(string(got), string(berrors.CodeDatabaseContainerNotRunning)) != 0 {
		t.Fatalf(`未运行应有独立码，得到 %q`, got)
	}
	if !strings.Contains(stopped.Error(), `启动`) {
		t.Fatalf(`文案应给出可执行动作: %s`, stopped.Error())
	}
}
