// store_extra_env_test.go 自定义版本标签与自定义环境变量的单元测试：
// select 枚举豁免、环境变量命名校验、编排文件 environment 注入。
package service

import (
	"strings"
	"testing"
)

func TestValidateSelectCustom(t *testing.T) {
	opts := []StoreOption{
		{Key: `MYSQL_VERSION`, Label: `镜像版本`, Type: StoreOptionTypeSelect, Required: true,
			Options: []StoreOptionChoice{{Value: `8.4`, Label: `8.4`}, {Value: `8.0`, Label: `8.0`}}},
	}
	values := map[string]string{`MYSQL_VERSION`: `5.7`}

	// 未标记自定义：枚举外的 5.7 被拒绝
	if err := ValidateStoreValues(opts, values); err == nil || !strings.Contains(err.Error(), `不在可选项内`) {
		t.Fatalf("枚举外取值应被拒绝, got %v", err)
	}
	// 标记自定义：5.7 放行
	if err := ValidateStoreValuesCustom(opts, values, map[string]struct{}{`MYSQL_VERSION`: {}}); err != nil {
		t.Fatalf("自定义标签应放行: %v", err)
	}
	// 自定义只豁免枚举，required 仍然生效
	if err := ValidateStoreValuesCustom(opts, map[string]string{}, map[string]struct{}{`MYSQL_VERSION`: {}}); err == nil {
		t.Fatal("自定义不豁免必填校验")
	}
	// 未标记的其他 select 仍受枚举约束
	opts2 := []StoreOption{
		{Key: `MODE`, Label: `模式`, Type: StoreOptionTypeSelect, Options: []StoreOptionChoice{{Value: `a`}}},
	}
	if err := ValidateStoreValuesCustom(opts2, map[string]string{`MODE`: `b`}, map[string]struct{}{}); err == nil {
		t.Fatal("未标记自定义的 select 仍应校验枚举")
	}
}

func TestValidateStoreExtraEnv(t *testing.T) {
	opts := []StoreOption{{Key: `MYSQL_VERSION`, Type: StoreOptionTypeSelect}}
	valid := []StoreEnvVar{{Name: `TZ`, Value: `Asia/Shanghai`}, {Name: `LOG_LEVEL`, Value: `debug`}}
	if err := ValidateStoreExtraEnv(valid, opts); err != nil {
		t.Fatalf("合法变量应通过: %v", err)
	}
	cases := []struct {
		name string
		envs []StoreEnvVar
		want string
	}{
		{`数字开头`, []StoreEnvVar{{Name: `1BAD`, Value: `x`}}, `不合法`},
		{`非法字符`, []StoreEnvVar{{Name: `A-B`, Value: `x`}}, `不合法`},
		{`内置前缀`, []StoreEnvVar{{Name: `STORE_APP_IDENT`, Value: `x`}}, `冲突`},
		{`渠道内置`, []StoreEnvVar{{Name: `CHANNEL_IMAGE`, Value: `x`}}, `冲突`},
		{`与参数重名`, []StoreEnvVar{{Name: `MYSQL_VERSION`, Value: `x`}}, `重名`},
		{`重复`, []StoreEnvVar{{Name: `TZ`, Value: `a`}, {Name: `TZ`, Value: `b`}}, `重复`},
		{`值含换行`, []StoreEnvVar{{Name: `TZ`, Value: "a\nb"}}, `换行`},
	}
	for _, tc := range cases {
		if err := ValidateStoreExtraEnv(tc.envs, opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s 应报 %q, got %v", tc.name, tc.want, err)
		}
	}
}

func TestInjectExtraEnv(t *testing.T) {
	envs := []StoreEnvVar{{Name: `TZ`, Value: `Asia/Shanghai`}, {Name: `FOO`, Value: `123`}}

	// environment 为映射：合并并覆盖同名
	compose := "services:\n  mysql:\n    image: mysql:8.4\n    environment:\n      TZ: UTC\n"
	out, err := injectExtraEnv(compose, envs)
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	if !strings.Contains(out, `TZ: Asia/Shanghai`) || !strings.Contains(out, `FOO: "123"`) {
		t.Fatalf("映射合并结果异常:\n%s", out)
	}

	// environment 为列表：追加 KEY=VALUE
	compose = "services:\n  app:\n    image: app\n    environment:\n      - A=1\n"
	out, err = injectExtraEnv(compose, envs)
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	if !strings.Contains(out, `TZ=Asia/Shanghai`) {
		t.Fatalf("列表追加结果异常:\n%s", out)
	}

	// 无 environment：自动创建
	compose = "services:\n  app:\n    image: app\n"
	out, err = injectExtraEnv(compose, envs)
	if err != nil || !strings.Contains(out, `environment:`) {
		t.Fatalf("自动创建 environment 失败: %v\n%s", err, out)
	}

	// 多服务取名称排序第一个；空名行跳过
	compose = "services:\n  alpha:\n    image: a\n  beta:\n    image: b\n"
	out, err = injectExtraEnv(compose, []StoreEnvVar{{Name: `  `, Value: `x`}, {Name: `FOO`, Value: `1`}})
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	if strings.Count(out, `FOO`) != 1 || !strings.Contains(out, `alpha`) && !strings.Contains(out, `FOO: "1"`) {
		t.Fatalf("多服务注入结果异常:\n%s", out)
	}

	// 无 services 段：原样返回
	if out, err = injectExtraEnv("# just a comment\n", envs); err != nil || strings.Compare(out, "# just a comment\n") != 0 {
		t.Fatalf("无 services 应原样返回: %q %v", out, err)
	}

	// 非法 YAML：报错由调用方降级
	if _, err := injectExtraEnv("\t- [broken", envs); err == nil {
		t.Fatal("非法 YAML 应报错")
	}
}
