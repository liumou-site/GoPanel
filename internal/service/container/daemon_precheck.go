// daemon_precheck.go 重启 Docker 前的配置预检（语法 + 版本两关）。
//
// 与 daemon_config_version.go 的分工：那边回答「这个字段能不能写」，
// 这边回答「**重启前**要不要因为它拦住重启」。两处共用同一份版本矩阵与判断，
// 只是使用场景不同：
//
//   - 保存时校验（UpdateDaemonConfig）：值不合法 / 字段当前版本不认识 → 拒绝写入；
//   - 重启前预检（verifyDaemonRestart）：把已被写入的历史配置也过一遍 ——
//     旧版本升级到新版本后，文件里可能留着新版本已移除的字段，新版本字段
//     也可能被手工写进旧引擎。预检若放过，重启就会把 Docker 打停。
//
// 预检不通过就**不动 Docker**（RestartStatusPrecheckFailed）：拿全机容器去试
// 一个已知会被拒绝的配置，没有意义。
package container

import (
	"encoding/json"
	"fmt"
	"os"
)

// verifiedRestartConfig 重启前预检的结果。
//
// Blocked 为真时**必须中止重启**；Advisories 是可以带进结果里提醒用户、
// 但不影响重启的说明（如「experimental 已废弃」）。
type verifiedRestartConfig struct {
	// Blocked 是否存在会阻止 Docker 启动的问题
	Blocked bool
	// Reason 阻断原因（Blocked 为真时非空）
	Reason string
	// Advisories 非阻断的提醒（已废弃字段等）
	Advisories []string
}

// verifyDaemonRestart 重启前预检 daemon.json：语法 → 组合 → 版本。
//
// 语法关：文件存在时必须是合法 JSON 对象（Docker 读不懂的 JSON 不必送进重启）。
// 组合关：字段之间的硬约束（开 IPv6 却没填地址池之类）与引擎版本无关，
// 文件本身就能判定会挂，不必等重启。
// 版本关只在**能拿到引擎版本**时生效 —— 拿不到版本却拦住重启，会让
// 「引擎已经挂了、想重启恢复」的场景彻底没辙，那是帮倒忙。
func (s *Service) verifyDaemonRestart() verifiedRestartConfig {
	version, vErr := s.EngineVersion()
	known := vErr == nil && version.Known()
	return verifyDaemonRestartAt(daemonJSONPath(), version, known)
}

// verifyDaemonRestartAt 路径与版本注入版预检（便于单测，生产由上面包装）。
//
// versionKnown=false（引擎不可达 / 解析失败）时跳过版本判断，只在结果里
// 记一句说明 —— 拿不到版本还拦住重启，会让「引擎已经挂了、想重启恢复」
// 的场景彻底没辙，那是帮倒忙。
func verifyDaemonRestartAt(path string, version DockerVersion, versionKnown bool) verifiedRestartConfig {
	out := verifiedRestartConfig{}
	raw, exists, err := readDaemonJSONRawAt(path)
	if err != nil {
		out.Blocked = true
		out.Reason = err.Error()
		return out
	}
	if !exists {
		// 没有配置文件：Docker 走默认配置，无字段版本可言
		return out
	}
	// 文件存在就必须是合法 JSON 对象：空文件（零字节）同样解析失败，
	// 与「没有配置文件」不是一回事，不能按默认配置放行。
	merged, err := decodeDaemonJSONMap(raw)
	if err != nil {
		out.Blocked = true
		out.Reason = fmt.Sprintf(`daemon.json 不是合法的 JSON，Docker 将无法启动: %s`, err.Error())
		return out
	}
	// 组合关：字段之间的硬约束（如开 IPv6 却没填地址池）与引擎版本无关，
	// 手写或由旧版面板写下的文件都可能踩中，重启前先拦一道比事后还原便宜。
	// 复用配置写入那一套口径（validateIPv6Combination）—— 同一份文件，
	// 无论是在面板里改的还是手写的，判断标准应当一致。
	if err := validateDaemonJSONCombination(raw); err != nil {
		out.Blocked = true
		out.Reason = err.Error()
		return out
	}
	if !versionKnown {
		out.Advisories = append(out.Advisories,
			`无法获取 Docker 版本，本次预检未做配置项版本校验`)
		return out
	}
	for _, issue := range collectVersionIssues(merged, version, true) {
		if issue.Blocking {
			out.Blocked = true
			// 只报第一条阻断项：改了再提交通常比一次看十条更省事
			out.Reason = fmt.Sprintf(`当前 Docker 版本 %s 与 daemon.json 不兼容：%s`,
				version.String(), issue.Message)
			return out
		}
		out.Advisories = append(out.Advisories, issue.Message)
	}
	return out
}

// decodeDaemonJSONMap 把 daemon.json 文本解析成裸 map（供字段级版本校验）。
func decodeDaemonJSONMap(raw []byte) (map[string]any, error) {
	merged := map[string]any{}
	if err := json.Unmarshal(raw, &merged); err != nil {
		return nil, err
	}
	return merged, nil
}

// readDaemonJSONRawAt 读取指定路径的 daemon.json。
//
// 第二个返回值区分「文件不存在」与「文件存在但为空」：前者 Docker 走默认配置、
// 视为正常；后者是一份读不出内容的文件，dockerd 解析不了就必须拦下 ——
// 零字节与「没有文件」是两件事，不能一并按「默认配置」放行。
func readDaemonJSONRawAt(path string) ([]byte, bool, error) {
	// #nosec G304 -- 生产调用固定 daemon.json 常量路径，测试注入临时路径
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	return raw, true, nil
}
