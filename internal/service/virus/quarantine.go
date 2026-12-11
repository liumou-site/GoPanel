// quarantine.go 隔离区管理：列表、还原与彻底删除。
package virus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
)

// QuarantineList 隔离区分页。
func (s *Service) QuarantineList(q *virusdata.QuarantineQuery) ([]*virusdata.Quarantine, int64, error) {
	return s.repo.ListQuarantine(q)
}

// RestoreQuarantine 把隔离文件还原到原路径（原路径已存在时拒绝，避免覆盖）。
func (s *Service) RestoreQuarantine(id uint) error {
	record, err := s.repo.QuarantineByID(id)
	if err != nil {
		return err
	}
	if strings.Compare(record.Status, virusdata.QuarantineStored) != 0 {
		return berrors.New(berrors.CodeInvalidInput, `该文件已不在隔离区`)
	}
	storedAbs := filepath.Join(`data`, record.StoredPath)
	if _, err = os.Stat(storedAbs); err != nil {
		return berrors.New(berrors.CodeInvalidInput, `隔离区文件已丢失，无法还原`)
	}
	if _, err = os.Stat(record.OriginalPath); err == nil {
		return berrors.New(berrors.CodeInvalidInput, `原路径已存在同名文件，请先移走后重试`)
	}
	// #nosec G301 -- 还原目标目录需保持业务原有可访问性（web 目录）、仅补建缺失父目录
	if err = os.MkdirAll(filepath.Dir(record.OriginalPath), 0o755); err != nil {
		return err
	}
	if err = moveFile(storedAbs, record.OriginalPath); err != nil {
		return err
	}
	record.Status = virusdata.QuarantineRestored
	record.RestoredAt = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
	return s.repo.UpdateQuarantine(record)
}

// DeleteQuarantine 从隔离区彻底删除文件（不可恢复）。
func (s *Service) DeleteQuarantine(id uint) error {
	record, err := s.repo.QuarantineByID(id)
	if err != nil {
		return err
	}
	if strings.Compare(record.Status, virusdata.QuarantineStored) == 0 {
		if err = os.Remove(filepath.Join(`data`, record.StoredPath)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	record.Status = virusdata.QuarantineDeleted
	record.RestoredAt = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
	return s.repo.UpdateQuarantine(record)
}

// ensureDirs 创建本域数据目录（隔离区 / 上传临时区）。
func ensureDirs() error {
	for _, dir := range []string{quarantineDir(), tempDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf(`创建目录 %s 失败: %v`, dir, err)
		}
	}
	return nil
}
