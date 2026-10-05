// service_about.go 程序信息与运行环境。
package upgrade

import (
	upgradedata "cnb.cool/liumou.site/GoPanel/internal/model/upgrade"

	"os"
	"path/filepath"
	"strings"
)

func (s *Service) About() upgradedata.AboutInfo {
	s.init()
	cfg := s.cfg
	// 版本类型与版本号分离展示：开发版的版本号恒定为 dev。
	// 构建线注入的可能是分支名（仅作内部标识）；开发通道比较新旧靠构建日期，
	// 版本号不参与比较，展示层收敛为固定值避免误导。
	version := cfg.Current
	if cfg.BuildChannel == ChannelDev {
		version = ChannelDev
	}
	return upgradedata.AboutInfo{
		Name:          `GoPanel`,
		Version:       version,
		Channel:       cfg.BuildChannel,
		ChannelLabel:  ChannelLabel(cfg.BuildChannel),
		Commit:        cfg.BuildCommit,
		BuildDate:     cfg.BuildDate,
		Package:       packageName(),
		GoVersion:     goVersion(),
		OS:            cfg.GOOS,
		Arch:          cfg.GOARCH,
		Author:        `坐公交也用券`,
		RepoURL:       cfg.WebHost + `/` + cfg.RepoSlug,
		ReleaseURL:    cfg.Endpoints().ReleaseURL(),
		UpgradeMethod: s.method(),
		TargetPath:    ExecutablePath(),
		Restartable:   s.method() == MethodBinary,
	}
}

// packageName 发行包标识（免费版 / 专业版）：环境变量覆盖 > 构建期注入
func packageName() string {
	if value := strings.TrimSpace(os.Getenv(`GOPANEL_PACKAGE`)); value != `` {
		return strings.ToLower(value)
	}
	return build.pkg
}

// pendingFilePath 等待替换的附件落盘路径（与程序同目录）
func pendingFilePath() string {
	return filepath.Join(filepath.Dir(ExecutablePath()), pendingFileName)
}
