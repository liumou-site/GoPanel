// container_files_test.go 容器文件上传参数的边界校验与协程泄露断言。
package container

import (
	"strings"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"go.uber.org/goleak"
)

func TestUploadContainerFileRejectsInvalidParams(t *testing.T) {
	defer goleak.VerifyNone(t)
	svc := &Service{}
	cases := []struct {
		name   string
		params containerdata.ContainerFileUploadParams
	}{
		{
			name: "空文件名",
			params: containerdata.ContainerFileUploadParams{
				Filename: ``,
				Size:     1,
			},
		},
		{
			name: "带路径的文件名",
			params: containerdata.ContainerFileUploadParams{
				Filename: `../escape.txt`,
				Size:     1,
			},
		},
		{
			name: "零字节文件",
			params: containerdata.ContainerFileUploadParams{
				Filename: `ok.txt`,
				Size:     0,
			},
		},
	}
	for _, tc := range cases {
		if err := svc.UploadContainerFile(tc.params); err == nil {
			t.Fatalf(`%s: 期望参数校验失败`, tc.name)
		} else if !strings.Contains(err.Error(), `文件名不合法`) && !strings.Contains(err.Error(), `文件大小`) {
			t.Fatalf(`%s: 错误信息不符合预期: %v`, tc.name, err)
		}
	}
}
