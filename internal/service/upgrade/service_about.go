// service_about.go 程序信息与运行环境。
package upgrade

import (
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"os"
	"path/filepath"
	"strings"
)

func (s *Service) About() upgradedata.AboutInfo {
	s.init()
	cfg := s.cfg
	// 版本类型与版本号分离展示：开发版的版本号取 gvt 版本集合锚点的实际版本
	// （如 0.10.1）——构建线注入的是分支名或 dev，不具版本语义；锚点未注入时
	// 兜底恒定 dev。开发通道比较新旧靠构建日期，版本号不参与比较。
	// 正式版的版本号仍是发布标签（与升级比较口径一致）。
	version := cfg.Current
	if strings.Compare(cfg.BuildChannel, ChannelDev) == 0 {
		if strings.Compare(cfg.BaseVersion, ``) != 0 {
			version = cfg.BaseVersion
		} else {
			version = ChannelDev
		}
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
		Restartable:   strings.Compare(s.method(), MethodBinary) == 0,
	}
}

// packageName 发行包标识（免费版 / 专业版）：环境变量覆盖 > 构建期注入
func packageName() string {
	if value := strings.TrimSpace(os.Getenv(`GOPANEL_PACKAGE`)); strings.Compare(value, ``) != 0 {
		return strings.ToLower(value)
	}
	return build.pkg
}

// pendingFilePath 等待替换的附件落盘路径（与程序同目录）
func pendingFilePath() string {
	return filepath.Join(filepath.Dir(ExecutablePath()), pendingFileName)
}
