// app_manifest.go 应用备份包的元数据清单：读写与恢复前校验。
//
// 包结构（单层 tar.gz）：
//
//	manifest.json          元数据（归属 / 内容清单）
//	app/workdir.tar.gz     应用工作目录整体（compose + .env + 目录内挂载）
//	mounts/<n>.tar.gz      工作目录之外的绝对 bind 挂载（可无）
//	db/<name>.sql.gz       关联库 dump（可无）
package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// manifestVersion 包格式版本（恢复时校验主版本兼容）
const manifestVersion = `1`

// AppManifest 应用备份包元数据。
type AppManifest struct {
	Version   string       `json:"version"`    // 包格式版本
	Target    string       `json:"target"`     // 固定为 backupdata.TargetApp
	Ident     string       `json:"ident"`      // 应用标识
	AppName   string       `json:"app_name"`   // 应用名
	AppType   string       `json:"app_type"`   // docker / binary
	RepoKey   string       `json:"repo_key"`   // 仓库键
	WorkDir   string       `json:"work_dir"`   // 备份时的工作目录
	Mounts    []string     `json:"mounts"`     // 工作目录之外的挂载路径
	Databases []ManifestDB `json:"databases"`  // 关联库清单
	CreatedAt int64        `json:"created_at"` // 备份时间（Unix 秒）
}

// ManifestDB 包内关联库条目。
type ManifestDB struct {
	InstanceUuid string `json:"instance_uuid"` // 实例 UUID
	InstanceName string `json:"instance_name"` // 实例名
	DbType       string `json:"db_type"`       // 归一化类型（mysql / postgresql / redis）
	DbName       string `json:"db_name"`       // 库名（redis 为空）
	FileName     string `json:"file_name"`     // 包内文件名 db/<name>.sql.gz
}

// appManifestParams 应用包元数据构建参数（聚合以满足 ≤4 参数规范）。
type appManifestParams struct {
	Ident   string
	AppName string
	AppType string
	RepoKey string
	WorkDir string
}

// newAppManifest 构建应用包元数据。
func newAppManifest(p appManifestParams) *AppManifest {
	return &AppManifest{
		Version:   manifestVersion,
		Target:    backupdata.TargetApp,
		Ident:     p.Ident,
		AppName:   p.AppName,
		AppType:   p.AppType,
		RepoKey:   p.RepoKey,
		WorkDir:   p.WorkDir,
		CreatedAt: time.Now().Unix(),
	}
}

// writeManifest 把清单落盘到 tmp 目录（备份打包第一步）。
func writeManifest(m *AppManifest, tmpDir string) error {
	data, err := json.MarshalIndent(m, ``, `  `)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tmpDir, `manifest.json`), data, 0o600)
}

// readAppManifest 从解包后的目录读取并校验清单。
func readAppManifest(extractDir string) (*AppManifest, error) {
	data, err := os.ReadFile(filepath.Join(extractDir, `manifest.json`)) // #nosec G304 -- 解包目录内固定文件名
	if err != nil {
		return nil, ErrManifestInvalid
	}
	m := &AppManifest{}
	if err = json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrManifestInvalid, err)
	}
	if strings.Compare(m.Target, backupdata.TargetApp) != 0 || strings.Compare(m.Ident, ``) == 0 {
		return nil, fmt.Errorf(`%w: 不是应用备份包`, ErrManifestInvalid)
	}
	return m, nil
}

// validateAgainst 校验包归属与目标应用一致（ident 必须匹配）。
func (m *AppManifest) validateAgainst(ident string) error {
	if strings.Compare(m.Ident, ident) != 0 {
		return fmt.Errorf(`%w: 备份属于应用 %q，与目标应用 %q 不一致`, ErrManifestInvalid, m.Ident, ident)
	}
	return nil
}

// requireFile 校验包内必备文件存在。
func requireFile(extractDir, name string) error {
	if _, err := os.Stat(filepath.Join(extractDir, name)); err != nil {
		return fmt.Errorf(`%w: 缺少 %s`, ErrManifestInvalid, name)
	}
	return nil
}
