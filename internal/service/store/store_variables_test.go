package service

import "testing"

// 必填参数校验应先并入声明默认值：应用声明了 default 时，提交缺失不报必填
func TestValidateStoreValuesFallsBackToDefault(t *testing.T) {
	options := []StoreOption{
		{Key: `HOST_PORT`, Label: `宿主机端口`, Type: StoreOptionTypePort, Required: true, Default: `4224`},
		{Key: `PASSWORD`, Label: `登录密码`, Type: StoreOptionTypePassword, Required: true},
	}
	// HOST_PORT 未提交：回退默认值 4224，校验通过；PASSWORD 无默认值仍报必填
	if err := ValidateStoreValues(options, nil); err == nil {
		t.Fatalf(`无默认值的必填参数缺失时应报错`)
	} else if err.Error() != `参数 登录密码 不能为空` {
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
