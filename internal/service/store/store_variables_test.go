package service

import (
	"strings"
	"testing"
)

// 必填参数校验应先并入声明默认值：应用声明了 default 时，提交缺失不报必填
func TestValidateStoreValuesFallsBackToDefault(t *testing.T) {
	options := []StoreOption{
		{Key: `HOST_PORT`, Label: `宿主机端口`, Type: StoreOptionTypePort, Required: true, Default: `4224`},
		{Key: `PASSWORD`, Label: `登录密码`, Type: StoreOptionTypePassword, Required: true},
	}
	// HOST_PORT 未提交：回退默认值 4224，校验通过；PASSWORD 无默认值仍报必填
	if err := ValidateStoreValues(options, nil); err == nil {
		t.Fatalf(`无默认值的必填参数缺失时应报错`)
	} else if strings.Compare(err.Error(), `参数 登录密码 不能为空`) != 0 {
		t.Fatalf(`报错信息不符: %v`, err)
	}
	// 两个必填参数都有值：通过
	if err := ValidateStoreValues(options, map[string]string{`HOST_PORT`: `8080`, `PASSWORD`: `secret123`}); err != nil {
		t.Fatalf(`完整提交不应报错: %v`, err)
	}
	// 提交空串同样回退默认值
	if err := ValidateStoreValues(options, map[string]string{`HOST_PORT`: ``, `PASSWORD`: `secret123`}); err != nil {
		t.Fatalf(`空串提交应回退默认值: %v`, err)
	}
}

// 数据库关联默认用户名：声明 user 时采用，未声明为空（安装期随机生成）
func TestStoreDatabaseDefaultUser(t *testing.T) {
	with := &StoreDatabase{User: `ipam`}
	if got := StoreDatabaseDefaultUser(with); strings.Compare(got, `ipam`) != 0 {
		t.Fatalf(`声明默认用户时应返回: %q`, got)
	}
	if got := StoreDatabaseDefaultUser(&StoreDatabase{}); strings.Compare(got, ``) != 0 {
		t.Fatalf(`未声明默认用户时应返回空: %q`, got)
	}
	if got := StoreDatabaseDefaultUser(nil); strings.Compare(got, ``) != 0 {
		t.Fatalf(`nil 组应返回空: %q`, got)
	}
}
