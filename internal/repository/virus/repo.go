// Package virus 病毒扫描域的数据访问（GORM，表结构见 model/virus）。
package virus

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// Repo 病毒扫描仓储。
type Repo struct{}

// New 创建仓储。
func New() *Repo { return &Repo{} }

// now 当前 Unix 秒。
func now() uint { return uint(time.Now().Unix()) } // #nosec G115 -- Unix 时间戳为正

// db 取数据库连接。
func db() (*gorm.DB, error) { return store.GetDB() }

// Setting 读取设置行，不存在时按默认值创建（幂等）。
func (r *Repo) Setting(def *virusdata.Setting) (*virusdata.Setting, error) {
	dbx, err := db()
	if err != nil {
		return nil, err
	}
	m := &virusdata.Setting{}
	err = dbx.First(m, `id`, 1).Error
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	def.Id = 1
	def.Created = now()
	def.Updated = def.Created
	if err = dbx.Create(def).Error; err != nil {
		return nil, err
	}
	return def, nil
}

// SaveSetting 保存设置行。
func (r *Repo) SaveSetting(m *virusdata.Setting) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	m.Updated = now()
	if m.Created == 0 {
		m.Created = m.Updated
	}
	return dbx.Save(m).Error
}

// CreateScan 新增扫描记录，回写自增 ID。
func (r *Repo) CreateScan(m *virusdata.Scan) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = now()
	}
	return dbx.Create(m).Error
}

// UpdateScan 更新扫描记录（按主键全字段保存）。
func (r *Repo) UpdateScan(m *virusdata.Scan) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	return dbx.Save(m).Error
}

// ScanByID 按主键取扫描记录。
func (r *Repo) ScanByID(id uint) (*virusdata.Scan, error) {
	dbx, err := db()
	if err != nil {
		return nil, err
	}
	m := &virusdata.Scan{}
	if err = dbx.First(m, `id`, id).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// ListScans 分页查询扫描记录。
func (r *Repo) ListScans(q *virusdata.ScanQuery) ([]*virusdata.Scan, int64, error) {
	dbx, err := db()
	if err != nil {
		return nil, 0, err
	}
	tx := dbx.Model(&virusdata.Scan{})
	if status := strings.TrimSpace(q.Status); status != `` {
		tx = tx.Where(`status = ?`, status)
	}
	if source := strings.TrimSpace(q.Source); source != `` {
		tx = tx.Where(`source = ?`, source)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != `` {
		tx = tx.Where(`target LIKE ?`, `%`+kw+`%`)
	}
	var total int64
	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	list := make([]*virusdata.Scan, 0, q.PageSize)
	err = tx.Order(`id DESC`).Offset(offset(q.Page, q.PageSize)).Limit(limit(q.PageSize)).Find(&list).Error
	return list, total, err
}

// CountScansSince 统计某时间点之后的扫描次数。
func (r *Repo) CountScansSince(since uint) (int64, error) {
	dbx, err := db()
	if err != nil {
		return 0, err
	}
	var n int64
	err = dbx.Model(&virusdata.Scan{}).Where(`created >= ?`, since).Count(&n).Error
	return n, err
}

// CountScans 统计扫描总次数。
func (r *Repo) CountScans() (int64, error) {
	dbx, err := db()
	if err != nil {
		return 0, err
	}
	var n int64
	err = dbx.Model(&virusdata.Scan{}).Count(&n).Error
	return n, err
}

// SumInfected 统计历史命中总数。
func (r *Repo) SumInfected() (int64, error) {
	dbx, err := db()
	if err != nil {
		return 0, err
	}
	var n int64
	err = dbx.Model(&virusdata.Scan{}).Select(`COALESCE(SUM(infected),0)`).Scan(&n).Error
	return n, err
}

// LastScan 最近一次扫描记录（没有时返回 nil）。
func (r *Repo) LastScan() (*virusdata.Scan, error) {
	dbx, err := db()
	if err != nil {
		return nil, err
	}
	m := &virusdata.Scan{}
	err = dbx.Order(`id DESC`).First(m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// CreateFinding 新增命中记录。
func (r *Repo) CreateFinding(m *virusdata.Finding) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = now()
	}
	return dbx.Create(m).Error
}

// ListFindings 分页查询命中记录。
func (r *Repo) ListFindings(q *virusdata.FindingQuery) ([]*virusdata.Finding, int64, error) {
	dbx, err := db()
	if err != nil {
		return nil, 0, err
	}
	tx := dbx.Model(&virusdata.Finding{})
	if q.ScanId > 0 {
		tx = tx.Where(`scan_id = ?`, q.ScanId)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != `` {
		tx = tx.Where(`path LIKE ? OR signature LIKE ?`, `%`+kw+`%`, `%`+kw+`%`)
	}
	var total int64
	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	list := make([]*virusdata.Finding, 0, q.PageSize)
	err = tx.Order(`id DESC`).Offset(offset(q.Page, q.PageSize)).Limit(limit(q.PageSize)).Find(&list).Error
	return list, total, err
}

// ListFindingsByScan 取某次扫描的全部命中（详情页用，不分页）。
func (r *Repo) ListFindingsByScan(scanID uint) ([]*virusdata.Finding, error) {
	dbx, err := db()
	if err != nil {
		return nil, err
	}
	list := make([]*virusdata.Finding, 0, 16)
	err = dbx.Where(`scan_id = ?`, scanID).Order(`id ASC`).Find(&list).Error
	return list, err
}

// CreateQuarantine 新增隔离区记录。
func (r *Repo) CreateQuarantine(m *virusdata.Quarantine) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = now()
	}
	return dbx.Create(m).Error
}

// UpdateQuarantine 更新隔离区记录。
func (r *Repo) UpdateQuarantine(m *virusdata.Quarantine) error {
	dbx, err := db()
	if err != nil {
		return err
	}
	return dbx.Save(m).Error
}

// QuarantineByID 按主键取隔离区记录。
func (r *Repo) QuarantineByID(id uint) (*virusdata.Quarantine, error) {
	dbx, err := db()
	if err != nil {
		return nil, err
	}
	m := &virusdata.Quarantine{}
	if err = dbx.First(m, `id`, id).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// ListQuarantine 分页查询隔离区。
func (r *Repo) ListQuarantine(q *virusdata.QuarantineQuery) ([]*virusdata.Quarantine, int64, error) {
	dbx, err := db()
	if err != nil {
		return nil, 0, err
	}
	tx := dbx.Model(&virusdata.Quarantine{})
	if status := strings.TrimSpace(q.Status); status != `` {
		tx = tx.Where(`status = ?`, status)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != `` {
		tx = tx.Where(`original_path LIKE ? OR signature LIKE ?`, `%`+kw+`%`, `%`+kw+`%`)
	}
	var total int64
	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	list := make([]*virusdata.Quarantine, 0, q.PageSize)
	err = tx.Order(`id DESC`).Offset(offset(q.Page, q.PageSize)).Limit(limit(q.PageSize)).Find(&list).Error
	return list, total, err
}

// CountQuarantine 统计仍在隔离区的文件数。
func (r *Repo) CountQuarantine() (int64, error) {
	dbx, err := db()
	if err != nil {
		return 0, err
	}
	var n int64
	err = dbx.Model(&virusdata.Quarantine{}).Where(`status = ?`, virusdata.QuarantineStored).Count(&n).Error
	return n, err
}

// offset / limit 归一化分页参数（与其它域的 1/20 缺省一致）。
func offset(page, size int) int {
	if page < 1 || size < 1 {
		return 0
	}
	return (page - 1) * size
}

func limit(size int) int {
	if size < 1 {
		return 20
	}
	if size > 200 {
		return 200
	}
	return size
}
