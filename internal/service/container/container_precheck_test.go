// container_precheck_test.go 创建容器「前置条件」报错的单测。
//
// 这里不连 Docker：真正可测的是「报错怎么翻译成业务错误」与「码是否稳定」，
// 那部分逻辑被抽成了纯函数 / 常量，能被钉住；容器是否真的存在则要连引擎，
// 属于端到端的事。
package container

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestContainerNameConflictCode 容器重名必须带码且文案给出两条出路。
//
// Docker 自己的报错是 `Conflict. The container name "/x" is already in use` ——
// 对站长来说既没说清是「名字」的问题，也没说能不能换个名。
func TestContainerNameConflictCode(t *testing.T) {
	err := berrors.New(berrors.CodeDockerContainerNameConflict,
		fmt.Sprintf(`容器 %s 已存在，请换一个名称或先删除同名容器`, `web`))
	if !errors.Is(err, &berrors.Error{Code: berrors.CodeDockerContainerNameConflict}) {
		t.Fatalf(`容器重名应带 DOCKER.CONTAINER.NAME_CONFLICT`)
	}
	if !strings.Contains(err.Error(), `换一个名称`) {
		t.Fatalf(`文案应给出可执行动作: %s`, err.Error())
	}
}

// TestImageNotFoundKeepsCause 镜像拉取失败的码要保留引擎原文（排障用），
// 而给用户看的 Error() 不带原文。
func TestImageNotFoundKeepsCause(t *testing.T) {
	cause := errors.New(`pull access denied for nosuch/image, repository does not exist`)
	err := berrors.Wrap(berrors.CodeDockerImageNotFound,
		`镜像 x 本地不存在且拉取失败，请检查镜像名是否正确`, cause)

	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeDockerImageNotFound)) != 0 {
		t.Fatalf(`错误码 = %q`, got)
	}
	if !errors.Is(err, cause) {
		t.Fatalf(`应能沿链找到引擎原文`)
	}
	if strings.Contains(err.Error(), `pull access denied`) {
		t.Fatalf(`用户文案不应含引擎原文: %s`, err.Error())
	}
	var coded *berrors.Error
	if !errors.As(err, &coded) || !strings.Contains(coded.Detail(), `pull access denied`) {
		t.Fatalf(`Detail() 应保留引擎原文供排障`)
	}
}
