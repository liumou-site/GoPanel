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
	return upgradedata.AboutInfo{
		Name:          `GoPanel`,
		Version:       cfg.Current,
		Package:       packageName(),
		GoVersion:     goVersion(),
		OS:            cfg.GOOS,
		Arch:          cfg.GOARCH,
		Author:        `坐公交也用券`,
		RepoURL:       cfg.WebHost + `/` + cfg.RepoSlug,
		ReleaseURL:    cfg.Endpoints().ReleaseURL(),
		UpgradeMethod: s.method(),
		InContainer:   false, // 部署形态为二进制宿主机安装，恒为 false（保留字段保证 API 兼容）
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
