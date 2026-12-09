// pull_strategy_test.go 拉取策略设置（归一化 / 校验 / 持久化）的单测。
package container

import (
	"strings"
	"testing"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// resetPullStrategyCache 重置拉取策略内存缓存（供测试隔离）。
func resetPullStrategyCache() {
	pullStrategyMu.Lock()
	defer pullStrategyMu.Unlock()
	pullStrategyCache, pullStrategyLoaded = nil, false
}

// TestNormalizePullStrategy 空值默认并行，无法识别返回空串交由校验报错。
func TestNormalizePullStrategy(t *testing.T) {
	cases := map[string]string{
		``:            PullStrategyParallel,
		`   `:         PullStrategyParallel,
		`PARALLEL`:    PullStrategyParallel,
		`serial`:      PullStrategySerial,
		` Serial `:    PullStrategySerial,
		`round-robin`: ``,
	}
	for in, want := range cases {
		if got := NormalizePullStrategy(in); strings.Compare(got, want) != 0 {
			t.Errorf("NormalizePullStrategy(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestValidatePullStrategy 合法值归一化返回，非法值报错。
func TestValidatePullStrategy(t *testing.T) {
	if got, err := ValidatePullStrategy(`serial`); err != nil || strings.Compare(got, PullStrategySerial) != 0 {
		t.Errorf("ValidatePullStrategy(serial) = %q %v", got, err)
	}
	if got, err := ValidatePullStrategy(``); err != nil || strings.Compare(got, PullStrategyParallel) != 0 {
		t.Errorf("空值应归一化为默认并行，实际 %q %v", got, err)
	}
	if _, err := ValidatePullStrategy(`bogus`); err == nil {
		t.Error("非法策略应报错")
	} else if !strings.Contains(err.Error(), `拉取策略不合法`) {
		t.Errorf("错误信息应可定位，实际 %v", err)
	}
}

// TestPullStrategySaveGet 保存后缓存生效，重置后从 KV 重载；坏 JSON 回退默认。
func TestPullStrategySaveGet(t *testing.T) {
	newSettingsTestEnv(t)

	cfg, err := PullStrategySave(PullStrategySerial)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("PullStrategySave 不应报错: %v", err)
	}
	if strings.Compare(cfg.Strategy, PullStrategySerial) != 0 {
		t.Errorf("保存结果 = %+v", cfg)
	}
	if got := PullStrategyGet(); strings.Compare(got.Strategy, PullStrategySerial) != 0 {
		t.Errorf("缓存读取异常: %+v", got)
	}

	// 重置后从 KV 重载
	resetPullStrategyCache()
	if got := PullStrategyGet(); strings.Compare(got.Strategy, PullStrategySerial) != 0 {
		t.Errorf("KV 重载异常: %+v", got)
	}

	// 非法值报错且不落库
	if _, err = PullStrategySave(`bogus`); err == nil {
		t.Error("非法策略应报错")
	}

	// 坏 JSON 回退默认并行
	if err = kvrepo.New().SetValue(`system`, `system.docker_pull_strategy`, `oops[`, `json`); err != nil {
		t.Fatalf("写 KV 失败: %v", err)
	}
	resetPullStrategyCache()
	if got := PullStrategyGet(); strings.Compare(got.Strategy, PullStrategyParallel) != 0 {
		t.Errorf("坏 JSON 应回退默认并行，实际 %+v", got)
	}
}
