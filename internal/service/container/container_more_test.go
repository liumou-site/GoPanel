// container_more_test.go 容器重命名 / 提交为镜像的入参校验单测
// （校验失败路径在触达 Docker 客户端之前返回，不依赖引擎）。
package container

import "testing"

func TestRenameContainerValidation(t *testing.T) {
	cases := []struct {
		name    string
		id      string
		newName string
		wantOK  bool
	}{
		{name: `空 ID`, id: ` `, newName: `web`, wantOK: false},
		{name: `空名称`, id: `abc123`, newName: `   `, wantOK: false},
		{name: `非法字符`, id: `abc123`, newName: `web stack`, wantOK: false},
		{name: `符号开头`, id: `abc123`, newName: `-web`, wantOK: false},
		{name: `超长名称`, id: `abc123`, newName: `a` + string(make([]byte, 200)), wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{}
			err := svc.RenameContainer(tc.id, tc.newName)
			if tc.wantOK && err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("期望校验失败，实际通过（不应触达 Docker 客户端）")
			}
		})
	}
}

func TestCommitContainerValidation(t *testing.T) {
	cases := []struct {
		name string
		req  CommitContainerRequest
	}{
		{name: `空 ID`, req: CommitContainerRequest{ID: ` `, Repo: `ops/web`}},
		{name: `空仓库名`, req: CommitContainerRequest{ID: `abc`, Repo: ` `}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{}
			if _, err := svc.CommitContainer(&tc.req); err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}
