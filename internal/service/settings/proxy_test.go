// proxy_test.go 代理地址设置的校验规则（纯逻辑，不依赖数据库；
// ProxySave 的合法路径要写 KV，这里只覆盖报错分支与测试结果组装）。
package settings

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

func TestProxySaveValidation(t *testing.T) {
	// 启用但未填地址 / 地址非法：应在触碰数据库前就报错
	if _, err := ProxySave(true, ``); err == nil {
		t.Error("启用代理且地址为空应报错")
	}
	if _, err := ProxySave(true, `ftp://1.2.3.4`); err == nil {
		t.Error("启用代理且协议不支持应报错")
	}
	if _, err := ProxySave(true, `http://`); err == nil {
		t.Error("启用代理且缺主机应报错")
	}
}

func TestProxyTestResult(t *testing.T) {
	// 非法地址：结果携带错误信息且不成功（测不通不是 panic / API 错误）
	result := ProxyTest(&settingsdata.ProxyTestRequest{Address: `ftp://1.2.3.4`})
	if result.Success || strings.Compare(result.Error, ``) == 0 {
		t.Errorf("非法地址应返回失败结果, got %+v", result)
	}
	// 未配置（无请求地址 + 无已保存配置）：明确报「未配置」
	result = ProxyTest(&settingsdata.ProxyTestRequest{})
	if result.Success || strings.Compare(result.Error, ``) == 0 {
		t.Errorf("未配置代理应返回失败结果, got %+v", result)
	}
}
