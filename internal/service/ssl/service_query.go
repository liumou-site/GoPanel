// service_query.go 证书查询：列表 / 详情 / 下拉选项 / 概览。
package ssl

import (
	"errors"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// List 分页查询证书
func (s *Service) List(query *certificatedata.QueryRequest) ([]*certificatedata.SSLCertView, int64, error) {
	query.Normalize()
	rows, total, err := certificateRepo.List(query)
	if err != nil {
		return nil, 0, err
	}
	bound, err := boundCounts()
	if err != nil {
		return nil, 0, err
	}
	views := make([]*certificatedata.SSLCertView, 0, len(rows))
	for _, row := range rows {
		view := NewView(row)
		view.BoundCount = bound[row.Uuid]
		views = append(views, view)
	}
	return views, total, nil
}

// Get 查询单张证书
func (s *Service) Get(uuid string) (*certificatedata.SSLCertView, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	view := NewView(m)
	bound, err := boundCounts()
	if err != nil {
		return nil, err
	}
	view.BoundCount = bound[m.Uuid]
	return view, nil
}

// Options 证书下拉选项（站点引用时选择）
func (s *Service) Options() ([]*certificatedata.SSLCertView, error) {
	rows, err := certificateRepo.ListAll()
	if err != nil {
		return nil, err
	}
	views := make([]*certificatedata.SSLCertView, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewView(row))
	}
	return views, nil
}

// Status 证书概览（含私有 CA 状态）
func (s *Service) Status() (*StatusView, error) {
	rows, err := certificateRepo.ListAll()
	if err != nil {
		return nil, err
	}
	view := &StatusView{Total: len(rows)}
	settings := RenewSettingsGet()
	nodes := settings.Nodes()
	view.RenewEnabled = settings.Enabled
	view.RenewNodes = nodes
	view.RenewNodeLabel = RenewNodeLabel()
	view.RenewInterval = settings.IntervalMinutes
	view.Nodes = make([]*NodeStatus, 0, len(nodes))
	for _, days := range nodes {
		view.Nodes = append(view.Nodes, &NodeStatus{Days: days})
	}
	for _, row := range rows {
		switch row.Source {
		case certificatedata.CertSourceManual:
			view.Manual++
		case certificatedata.CertSourceACME:
			view.ACME++
		default:
			view.Internal++
		}
		if strings.EqualFold(row.Source, certificatedata.CertSourceACME) && strings.EqualFold(row.AutoRenew, `on`) && strings.Compare(row.DNSAccountUuid, ``) != 0 {
			view.AutoRenewable++
		}
		if strings.Compare(row.LastError, ``) != 0 {
			view.RenewFailed++
		}
		remaining := row.ExpiringIn()
		if row.Expired() {
			view.Expired++
		} else if remaining >= 0 && remaining <= 30 {
			view.Expiring++
		}
		if remaining < 0 {
			continue
		}
		for _, node := range view.Nodes {
			if remaining <= node.Days {
				node.Total++
			}
		}
	}
	if ca, err := EnsureCA(); err == nil {
		view.CAReady = true
		view.CANotBefore = util.ToUint(ca.cert.NotBefore.Unix())
		view.CANotAfter = util.ToUint(ca.cert.NotAfter.Unix())
	}
	return view, nil
}
