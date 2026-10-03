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

// 变量覆盖默认值渲染：${VAR} 保留为 ${VAR:-默认值}，供 .env 覆盖
func TestRenderStoreTemplateWithDefaults(t *testing.T) {
	vars := map[string]string{
		`HTTP_PORT`:    `8080`,
		`IMAGE`:        `mysql:8.4`,
		`PASSWORD`:     `a$b`,
		`EMPTY`:        ``,
		`WITH_BRACE`:   `x{y}`,
		`UNREFERENCED`: `ignored`,
	}
	text := `services:
  web:
    image: ${IMAGE}
    ports:
      - "${HTTP_PORT}:80"
    environment:
      PASSWORD: "${PASSWORD}"
      EMPTY_VAR: "${EMPTY}"
      BRACE_VAR: "${WITH_BRACE}"
      UNKNOWN: "${NOT_IN_VARS}"
`
	want := `services:
  web:
    image: ${IMAGE:-mysql:8.4}
    ports:
      - "${HTTP_PORT:-8080}:80"
    environment:
      PASSWORD: "${PASSWORD:-a$$b}"
      EMPTY_VAR: "${EMPTY:-}"
      BRACE_VAR: "${WITH_BRACE}"
      UNKNOWN: "${NOT_IN_VARS:-}"
`
	if got := RenderStoreTemplateWithDefaults(text, vars); got != want {
		t.Fatalf(`渲染结果不符:\n--- got ---\n%s\n--- want ---\n%s`, got, want)
	}
	// 不包含 ${ 的文本原样返回，且不含默认值的模板不受影响
	if got := RenderStoreTemplateWithDefaults(`no placeholder`, vars); got != `no placeholder` {
		t.Fatalf(`无占位符时应原样返回: %q`, got)
	}
	// 值含 { } 时退化为 ${VAR}（无法安全内嵌默认值，交由 .env 提供）
	if got := RenderStoreTemplateWithDefaults(`x: "${WITH_BRACE}"`, vars); got != `x: "${WITH_BRACE}"` {
		t.Fatalf(`含花括号值应退化为裸变量: %q`, got)
	}
}

// 数据库关联默认用户名：声明 user 时采用，未声明为空（安装期随机生成）
func TestStoreDatabaseDefaultUser(t *testing.T) {
	with := &StoreDatabase{User: `ipam`}
	if got := StoreDatabaseDefaultUser(with); got != `ipam` {
		t.Fatalf(`声明默认用户时应返回: %q`, got)
	}
	if got := StoreDatabaseDefaultUser(&StoreDatabase{}); got != `` {
		t.Fatalf(`未声明默认用户时应返回空: %q`, got)
	}
	if got := StoreDatabaseDefaultUser(nil); got != `` {
		t.Fatalf(`nil 组应返回空: %q`, got)
	}
}
