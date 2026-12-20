// 操作日志查询与清理。
package operationlog

import (
	"strconv"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
	repo "cnb.cool/liumou178/GoPanel/internal/repository/operationlog"

	"go.uber.org/zap"
)

// listRepo 查询/清理需要具体仓储（Repo 接口只含写入）。
var listRepo = repo.New()

// List 分页查询操作日志。
func (s *Service) List(params *operationlog.ListParams) (*operationlog.ListResult, error) {
	params.Normalize()
	if !ValidCategory(params.Category) {
		params.Category = ``
	}
	rows, page, err := listRepo.List(params)
	if err != nil {
		return nil, err
	}
	res := &operationlog.ListResult{List: rows, Page: params.Page, Size: params.Size}
	if page != nil {
		res.Total = page.Total
	}
	return res, nil
}

// Clean 清理历史操作日志，返回删除条数与实际生效的保留天数。
//
// 保留天数由请求决定（默认 DefaultKeepDays），All 时忽略天数清空；
// 删除动作本身会记一条审计（否则「谁清了日志」无从追溯）。
func (s *Service) Clean(req *operationlog.CleanRequest, operator, ip string) (*operationlog.CleanResponse, error) {
	keepDays := req.KeepDays
	if req.All {
		keepDays = 0
	} else if keepDays <= 0 {
		keepDays = operationlog.DefaultKeepDays
	}
	cutoff := time.Now()
	if keepDays > 0 {
		cutoff = cutoff.AddDate(0, 0, -keepDays)
	} else {
		// 清空全部：以「明天」为界，避免边缘记录因秒级误差残留
		cutoff = cutoff.AddDate(0, 0, 1)
	}
	category := strings.TrimSpace(req.Category)
	if !ValidCategory(category) {
		category = ``
	}
	deleted, err := listRepo.DeleteBefore(cutoff, category)
	if err != nil {
		return nil, err
	}
	logger.Info(`操作日志已清理`,
		zap.Int64(`deleted`, deleted),
		zap.Int(`keep_days`, keepDays),
		zap.String(`category`, category),
		zap.String(`operator`, operator))
	// 清理本身也是一次审计事件：先删后写，保证这条记录不会被自己删掉
	s.Record(Entry{
		Category: ngingdata.OperationCategoryWrite,
		Action:   ngingdata.OperationActionDelete,
		UserID:   operator,
		Method:   `DELETE`,
		Path:     `/api/operation-log`,
		Status:   200,
		Message:  `清理操作日志，保留 ` + strconv.Itoa(keepDays) + ` 天，删除 ` + strconv.FormatInt(deleted, 10) + ` 条`,
		IP:       ip,
	})
	return &operationlog.CleanResponse{Deleted: deleted, KeepDays: keepDays}, nil
}

// PurgeDefault 按默认保留天数清理（供后台定时任务复用）。
// 无数据删除时不写审计，避免后台任务每天产生无意义日志；发生删除时记录一条 system 审计。
func (s *Service) PurgeDefault() {
	cutoff := time.Now().AddDate(0, 0, -operationlog.DefaultKeepDays)
	deleted, err := listRepo.DeleteBefore(cutoff, ``)
	if err != nil {
		logger.Warn(`后台清理操作日志失败`, zap.Error(err))
		return
	}
	if deleted <= 0 {
		return
	}
	logger.Info(`操作日志已按保留策略清理`,
		zap.Int64(`deleted`, deleted),
		zap.Int(`keep_days`, operationlog.DefaultKeepDays))
	s.Record(Entry{
		Category: ngingdata.OperationCategoryWrite,
		Action:   ngingdata.OperationActionDelete,
		UserID:   `system`,
		Method:   `DELETE`,
		Path:     `/api/operation-log`,
		Status:   200,
		Message:  `后台自动清理操作日志，保留 ` + strconv.Itoa(operationlog.DefaultKeepDays) + ` 天，删除 ` + strconv.FormatInt(deleted, 10) + ` 条`,
	})
}
