// query.go 扫描记录 / 命中记录的查询与展示映射。
package virus

import (
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
)

// Scans 分页查询扫描记录。
func (s *Service) Scans(q *virusdata.ScanQuery) ([]virusdata.ScanItem, int64, error) {
	list, total, err := s.repo.ListScans(q)
	if err != nil {
		return nil, 0, err
	}
	items := make([]virusdata.ScanItem, 0, len(list))
	for _, m := range list {
		items = append(items, scanItem(m))
	}
	return items, total, nil
}

// Findings 分页查询命中记录。
func (s *Service) Findings(q *virusdata.FindingQuery) ([]virusdata.FindingItem, int64, error) {
	list, total, err := s.repo.ListFindings(q)
	if err != nil {
		return nil, 0, err
	}
	items := make([]virusdata.FindingItem, 0, len(list))
	for _, m := range list {
		items = append(items, findingItem(m))
	}
	return items, total, nil
}

// ScanDetail 扫描详情：记录 + 全部命中。
func (s *Service) ScanDetail(id uint) (*virusdata.ScanDetail, error) {
	m, err := s.repo.ScanByID(id)
	if err != nil {
		return nil, berrors.New(berrors.CodeInvalidInput, `扫描记录不存在`)
	}
	findings, err := s.repo.ListFindingsByScan(id)
	if err != nil {
		return nil, err
	}
	items := make([]virusdata.FindingItem, 0, len(findings))
	for _, f := range findings {
		items = append(items, findingItem(f))
	}
	return &virusdata.ScanDetail{Scan: scanItem(m), Findings: items}, nil
}

// scanItem 扫描记录 → 展示条目。
func scanItem(m *virusdata.Scan) virusdata.ScanItem {
	return virusdata.ScanItem{
		Id:          m.Id,
		TaskId:      m.TaskId,
		Target:      m.Target,
		Source:      m.Source,
		Status:      m.Status,
		Files:       m.Files,
		Infected:    m.Infected,
		Skipped:     m.Skipped,
		Quarantined: m.Quarantined,
		Bytes:       m.Bytes,
		Message:     m.Message,
		Started:     m.Started,
		Finished:    m.Finished,
		Created:     m.Created,
	}
}

// findingItem 命中记录 → 展示条目。
func findingItem(m *virusdata.Finding) virusdata.FindingItem {
	return virusdata.FindingItem{
		Id:           m.Id,
		ScanId:       m.ScanId,
		Path:         m.Path,
		Signature:    m.Signature,
		Size:         m.Size,
		Action:       m.Action,
		QuarantineId: m.QuarantineId,
		Source:       m.Source,
		Created:      m.Created,
	}
}
