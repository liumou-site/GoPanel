// docker_engine.go Docker 引擎版本体检：版本过低要说明、要给升级建议。
//
// 为什么单列：面板经过版本协商后能接管低到 18.09 的引擎，接管层面「能用」；
// 但体检的口径是「该不该停在旧版本」——旧引擎存在已知安全修复缺口，
// 且部分接口能力受限（如 system df 详细用量、镜像共享层统计）。接管成功
// 不代表健康，所以这里按「建议版本 26」给 warning，而不是跟着接管门槛走。
package systemcheck

import (
	"fmt"
	"strconv"
	"strings"
)

// Docker 引擎版本的体检口径。
const (
	// dockerMinManagedMajor / dockerMinManagedMinor 面板可正常接管的最低引擎版本（18.09）。
	// 低于它时面板部分能力受限，体检要说「低于面板最低支持版本」。
	dockerMinManagedMajor = 18
	dockerMinManagedMinor = 9
	// dockerRecommendedMajor 面板建议的引擎版本（26 起 daemon.json 配置项
	// 版本边界可逐项判断，IPv6 网络行为也已定型）。
	dockerRecommendedMajor = 26
)

// dockerVersionItem 引擎版本体检项。
//
// 采集用 docker info 的 ServerVersion（与 dockerRootDir 同一个二进制、同一套
// probe 口径）。两种情况**不产出条目**，不硬凑结论：
//   - daemon 没在跑（命令无输出）：版本无从谈起，安装项已由其余条目覆盖；
//   - 版本串解析不出来：宁可缺一条，也不编造「版本异常」误导用户。
func dockerVersionItem(p *probe) *Item {
	raw := strings.TrimSpace(p.Run(`docker`, `info`, `--format`, `{{.ServerVersion}}`))
	major, minor, ok := parseEngineVersion(raw)
	if !ok {
		return nil
	}
	if major >= dockerRecommendedMajor {
		return &Item{
			Category: CategoryDocker,
			Level:    LevelOK,
			Title:    fmt.Sprintf(`Docker 版本满足建议（%s）`, raw),
			Detail:   fmt.Sprintf(`引擎版本 %s 高于建议版本 %d.0，daemon.json 配置项的版本边界可逐项判断`, raw, dockerRecommendedMajor),
			Target:   dockerDaemonFile,
		}
	}
	detail := fmt.Sprintf(`引擎版本 %s 低于建议版本 %d.0：26 起 IPv6 网络行为定型、daemon.json 未知字段会被明确拒绝，旧引擎上这些行为只能靠猜测`, raw, dockerRecommendedMajor)
	if major < dockerMinManagedMajor || (major == dockerMinManagedMajor && minor < dockerMinManagedMinor) {
		detail = fmt.Sprintf(`引擎版本 %s 低于面板最低支持版本 18.09，接管后部分能力受限（如用量统计、共享层统计）`, raw)
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelWarning,
		Title:    fmt.Sprintf(`Docker 版本过低（%s）`, raw),
		Detail:   detail,
		Target:   dockerDaemonFile,
		Advice:   fmt.Sprintf(`建议升级 Docker 至 %d.0 及以上：先备份镜像与数据卷，再切换到官方 docker-ce 仓库（发行版自带包通常滞后严重）并迁移数据`, dockerRecommendedMajor),
	}
}

// parseEngineVersion 解析引擎版本串为 (major, minor)。
//
// 兼容真实上报形态：26.1.3 / 18.09.1 / v28.3.2 / 26.1.0-rc1 / 29.1.5+dfsg1。
// 前缀与 -rc / +dfsg 后缀截掉再分段；次版本解析失败不致命（记 0），
// 主版本解析不出来才判「解析不出」。
func parseEngineVersion(raw string) (int, int, bool) {
	text := strings.TrimPrefix(strings.TrimSpace(raw), `v`)
	if strings.Compare(text, ``) == 0 {
		return 0, 0, false
	}
	if idx := strings.IndexAny(text, `-+ `); idx >= 0 {
		text = text[:idx]
	}
	parts := strings.Split(text, `.`)
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor := 0
	if len(parts) > 1 {
		if v, mErr := strconv.Atoi(parts[1]); mErr == nil {
			minor = v
		}
	}
	return major, minor, true
}
