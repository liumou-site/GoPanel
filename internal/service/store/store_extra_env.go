// store_extra_env.go 安装时的自定义环境变量：校验与编排文件注入。
//
// 自定义环境变量有两条落地路径：
//  1. 并入变量表随 .env 落盘（0600 明文规范），compose 模板可用 ${VAR} 引用；
//  2. 注入编排文件第一个服务的 environment（同名覆盖已声明的值），保证
//     未被模板引用的变量也能进入容器。YAML 解析失败时降级为仅写 .env。
package service

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// storeEnvNameRe 环境变量命名规范
var storeEnvNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidateStoreExtraEnv 校验自定义环境变量：命名规范、系统内置保留、
// 与应用声明参数不重名、不重复、值不含换行。
func ValidateStoreExtraEnv(envs []StoreEnvVar, options []StoreOption) error {
	if len(envs) == 0 {
		return nil
	}
	declared := make(map[string]struct{}, len(options))
	for _, opt := range options {
		declared[opt.Key] = struct{}{}
	}
	seen := make(map[string]struct{}, len(envs))
	for _, item := range envs {
		name := strings.TrimSpace(item.Name)
		if strings.Compare(name, ``) == 0 {
			continue // 空名行由调用方跳过，视为未填写
		}
		if !storeEnvNameRe.MatchString(name) {
			return fmt.Errorf(`环境变量名 %q 不合法（仅允许字母数字下划线，且不能以数字开头）`, name)
		}
		if strings.HasPrefix(name, builtinStoreVarPrefix) || strings.HasPrefix(name, `CHANNEL`) {
			return fmt.Errorf(`环境变量名 %s 与系统内置变量前缀冲突`, name)
		}
		if _, ok := declared[name]; ok {
			return fmt.Errorf(`环境变量名 %s 与安装参数重名，请直接修改对应参数值`, name)
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf(`环境变量名 %s 重复`, name)
		}
		seen[name] = struct{}{}
		if strings.ContainsAny(item.Value, "\n\r") {
			return fmt.Errorf(`环境变量 %s 的值不能包含换行`, name)
		}
	}
	return nil
}

// injectExtraEnv 把自定义环境变量注入编排文件第一个服务的 environment
// （同名覆盖已声明的值）。无 services 段时原样返回；YAML 解析失败返回错误。
func injectExtraEnv(composeText string, envs []StoreEnvVar) (string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, err
	}
	services, ok := doc[`services`].(map[string]any)
	if !ok || len(services) == 0 {
		return composeText, nil
	}
	// 商店应用约定单服务；多服务时取名称排序后的第一个，保证行为确定
	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	first, ok := services[names[0]].(map[string]any)
	if !ok || first == nil {
		return composeText, nil
	}
	switch env := first[`environment`].(type) {
	case map[string]any:
		if env == nil {
			return composeText, nil
		}
		for _, item := range envs {
			if strings.Compare(strings.TrimSpace(item.Name), ``) == 0 {
				continue
			}
			env[item.Name] = item.Value
		}
	case []any:
		for _, item := range envs {
			if strings.Compare(strings.TrimSpace(item.Name), ``) == 0 {
				continue
			}
			env = append(env, item.Name+`=`+item.Value)
		}
		first[`environment`] = env
	default:
		merged := map[string]any{}
		for _, item := range envs {
			if strings.Compare(strings.TrimSpace(item.Name), ``) == 0 {
				continue
			}
			merged[item.Name] = item.Value
		}
		if len(merged) > 0 {
			first[`environment`] = merged
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, err
	}
	return string(out), nil
}

// StoreEnvVar 用户追加的自定义环境变量
type StoreEnvVar struct {
	Name  string `json:"name"`  // 变量名（字母数字下划线，不以数字开头）
	Value string `json:"value"` // 变量值
}

// storeCustomSet 把自定义取值参数键列表转为集合
func storeCustomSet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[strings.TrimSpace(key)] = struct{}{}
	}
	return set
}

// storeWorkRoot 返回应用落盘根目录（data/store）
